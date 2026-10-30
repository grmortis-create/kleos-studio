// Package update keeps Kleos Studio up to date from GitHub Releases.
//
// Releases are built by .github/workflows/release.yml when a version tag
// (v1.2.3) is pushed. Each release carries one binary per platform
// (kleos-windows-amd64.exe, kleos-macos-arm64, kleos-linux-amd64 ...) and a
// checksums.txt file. The updater downloads the binary for this platform,
// checks its SHA-256, swaps it with the running program and restarts.
// Only the program file changes; the data folder is never touched.
package update

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Info describes the latest release compared with the running version.
type Info struct {
	Current     string    `json:"current"`
	Latest      string    `json:"latest"`
	Available   bool      `json:"available"`
	Notes       string    `json:"notes"`
	URL         string    `json:"url"` // release page
	PublishedAt time.Time `json:"publishedAt"`
	Asset       string    `json:"asset"` // file for this platform
	Repo        string    `json:"repo"`
	CheckedAt   time.Time `json:"checkedAt"`
	Error       string    `json:"error,omitempty"`
	DevBuild    bool      `json:"devBuild"` // running a local development build
}

type asset struct {
	Name string `json:"name"`
	URL  string `json:"url"` // API URL (works for private repos with a token)
	Size int64  `json:"size"`
}

type release struct {
	Tag         string    `json:"tag_name"`
	Body        string    `json:"body"`
	HTMLURL     string    `json:"html_url"`
	PublishedAt time.Time `json:"published_at"`
	Draft       bool      `json:"draft"`
	Prerelease  bool      `json:"prerelease"`
	Assets      []asset   `json:"assets"`
}

// Updater checks and installs releases. Safe for concurrent use.
type Updater struct {
	Current string
	HTTP    *http.Client
	API     string // https://api.github.com (overridable in tests)

	mu   sync.Mutex
	last Info
	rel  *release
}

// New creates an updater for the running version.
func New(current string) *Updater {
	return &Updater{Current: current, HTTP: &http.Client{Timeout: 5 * time.Minute}, API: "https://api.github.com"}
}

// AssetName is the release file for this platform.
func AssetName() string {
	osName := runtime.GOOS
	if osName == "darwin" {
		osName = "macos"
	}
	name := fmt.Sprintf("kleos-%s-%s", osName, runtime.GOARCH)
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return name
}

// Last returns the result of the latest check.
func (u *Updater) Last() Info {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.last
}

func (u *Updater) get(ctx context.Context, url, token, accept string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", "kleos-studio-updater")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := u.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		resp.Body.Close()
		switch resp.StatusCode {
		case http.StatusNotFound:
			return nil, errors.New("no release found (check the repository name; a private repository needs a GitHub token in Settings → Updates)")
		case http.StatusUnauthorized, http.StatusForbidden:
			return nil, fmt.Errorf("GitHub refused access (%d): check the token", resp.StatusCode)
		}
		return nil, fmt.Errorf("GitHub %s: %s", resp.Status, strings.TrimSpace(string(b)))
	}
	return resp, nil
}

// Check asks GitHub for the latest release of repo ("owner/name").
func (u *Updater) Check(ctx context.Context, repo, token string) Info {
	info := Info{Current: u.Current, Repo: repo, CheckedAt: time.Now().UTC(), Asset: AssetName(), DevBuild: isDev(u.Current)}
	defer func() {
		u.mu.Lock()
		u.last = info
		u.mu.Unlock()
	}()
	repo = strings.Trim(strings.TrimSpace(repo), "/")
	if strings.Count(repo, "/") != 1 {
		info.Error = "set the GitHub repository (owner/name) in Settings → Updates"
		return info
	}
	resp, err := u.get(ctx, fmt.Sprintf("%s/repos/%s/releases/latest", u.API, repo), token, "application/vnd.github+json")
	if err != nil {
		info.Error = err.Error()
		return info
	}
	defer resp.Body.Close()
	var rel release
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		info.Error = "could not read the release: " + err.Error()
		return info
	}
	info.Latest = strings.TrimPrefix(rel.Tag, "v")
	info.Notes = rel.Body
	info.URL = rel.HTMLURL
	info.PublishedAt = rel.PublishedAt
	info.Available = Newer(info.Latest, u.Current)
	if info.Available && findAsset(rel.Assets, AssetName()) == nil {
		info.Available = false
		info.Error = "the latest release has no file for this computer (" + AssetName() + ")"
	}
	u.mu.Lock()
	u.rel = &rel
	u.mu.Unlock()
	return info
}

func findAsset(as []asset, name string) *asset {
	for i := range as {
		if as[i].Name == name {
			return &as[i]
		}
	}
	return nil
}

func isDev(v string) bool { return v == "" || strings.Contains(v, "dev") }

// Newer reports whether version a is newer than b (semantic versions,
// "1.2.3"; anything after "+" or "-" is ignored). A development build is
// never newer than a release.
func Newer(a, b string) bool {
	pa, oka := parse(a)
	pb, okb := parse(b)
	if !oka {
		return false
	}
	if !okb {
		return true
	}
	for i := 0; i < 3; i++ {
		if pa[i] != pb[i] {
			return pa[i] > pb[i]
		}
	}
	return false
}

func parse(v string) ([3]int, bool) {
	var out [3]int
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexAny(v, "+-"); i >= 0 {
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	if len(parts) == 0 || parts[0] == "" {
		return out, false
	}
	for i := 0; i < 3 && i < len(parts); i++ {
		n, err := strconv.Atoi(parts[i])
		if err != nil {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

// Install downloads the release binary for this platform, verifies its
// checksum and replaces the running executable. The caller restarts.
func (u *Updater) Install(ctx context.Context, repo, token string) (string, error) {
	info := u.Check(ctx, repo, token)
	if info.Error != "" {
		return "", errors.New(info.Error)
	}
	if !info.Available {
		return "", errors.New("you already run the latest version")
	}
	u.mu.Lock()
	rel := u.rel
	u.mu.Unlock()
	bin := findAsset(rel.Assets, AssetName())
	sums := findAsset(rel.Assets, "checksums.txt")
	if bin == nil || sums == nil {
		return "", errors.New("the release is missing the program file or checksums.txt")
	}
	want, err := u.checksum(ctx, sums.URL, token, bin.Name)
	if err != nil {
		return "", err
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	exe, _ = filepath.EvalSymlinks(exe)
	tmp := exe + ".new"
	if err := u.download(ctx, bin.URL, token, tmp, want); err != nil {
		os.Remove(tmp)
		return "", err
	}
	if err := swap(ctx, exe, tmp); err != nil {
		os.Remove(tmp)
		return "", err
	}
	return info.Latest, nil
}

// swap moves the running program exe aside and puts tmp in its place.
// Renaming a running program is allowed on Windows, macOS and Linux. An old
// copy that still runs keeps its file locked on Windows, so a locked
// exe.old gets a free name instead; an antivirus scan can hold a file for a
// moment, so each rename is tried a few times.
func swap(ctx context.Context, exe, tmp string) error {
	old := exe + ".old"
	if err := os.Remove(old); err != nil && !errors.Is(err, os.ErrNotExist) {
		old = fmt.Sprintf("%s.old-%s", exe, time.Now().Format("20060102-150405"))
	}
	if err := retryRename(ctx, exe, old); err != nil {
		return fmt.Errorf("cannot replace the program: %w. Close every other copy of Kleos Studio (Task Manager → %s) and try again", err, filepath.Base(exe))
	}
	if err := retryRename(ctx, tmp, exe); err != nil {
		_ = os.Rename(old, exe)
		return fmt.Errorf("cannot put the new program in place: %w", err)
	}
	return nil
}

// renameTries and renameWait bound the retries of one rename.
var (
	renameTries = 6
	renameWait  = time.Second
)

func retryRename(ctx context.Context, from, to string) error {
	var err error
	for i := 0; i < renameTries; i++ {
		if err = os.Rename(from, to); err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(renameWait):
		}
	}
	return err
}

func (u *Updater) checksum(ctx context.Context, url, token, name string) (string, error) {
	resp, err := u.get(ctx, url, token, "application/octet-stream")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	sc := bufio.NewScanner(io.LimitReader(resp.Body, 1<<20))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name {
			return strings.ToLower(f[0]), nil
		}
	}
	return "", fmt.Errorf("checksums.txt has no entry for %s", name)
}

func (u *Updater) download(ctx context.Context, url, token, dst, wantSHA string) error {
	resp, err := u.get(ctx, url, token, "application/octet-stream")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, 512<<20)); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != wantSHA {
		return fmt.Errorf("checksum mismatch: the download is damaged (got %s…)", got[:12])
	}
	return nil
}

// CleanupOld removes the previous program files left by updates (exe.old
// and exe.old-<time>). A file that an old copy still uses stays; the next
// cleanup removes it.
func CleanupOld() {
	if exe, err := os.Executable(); err == nil {
		cleanupOld(exe)
	}
}

func cleanupOld(exe string) {
	_ = os.Remove(exe + ".old")
	// No filepath.Glob: the folder name may hold pattern characters ("[").
	dir, base := filepath.Split(exe)
	entries, err := os.ReadDir(filepath.Clean(dir))
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), base+".old-") {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}
