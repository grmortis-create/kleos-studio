// Package clipengine installs, updates and runs the built-in clip engine: a
// small Python service that cuts long videos into captioned Shorts. Its
// source ships inside the ViewForge program, so every studio update also updates
// the engine. Python, its packages, ffmpeg, deno and the speech model are
// downloaded one time into <data>/clipengine.
package clipengine

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ErrNotInstalled is returned when the engine was never installed.
var ErrNotInstalled = errors.New("the built-in clip engine is not installed")

const (
	pythonVersion = "3.12"
	healthWait    = 2 * time.Minute
	maxLogBytes   = 20 << 20
)

// Status is shown in Settings and on the Shorts page.
type Status struct {
	Supported        bool    `json:"supported"`
	Installed        bool    `json:"installed"`
	Phase            string  `json:"phase"` // "" | installing | updating | starting | running | stopped | error
	Running          bool    `json:"running"`
	URL              string  `json:"url,omitempty"`
	Version          string  `json:"version"`                    // engine version inside this ViewForge program
	InstalledVersion string  `json:"installedVersion,omitempty"` // engine version on disk
	Message          string  `json:"message,omitempty"`
	Progress         float64 `json:"progress,omitempty"`
	Error            string  `json:"error,omitempty"`
	GPU              string  `json:"gpu,omitempty"` // NVIDIA GPU found on this PC
	UseGPU           bool    `json:"useGpu"`
	FFmpeg           string  `json:"ffmpeg,omitempty"`    // bundled | system
	JSRuntime        string  `json:"jsRuntime,omitempty"` // deno | node
	DiskBytes        int64   `json:"diskBytes"`
	Dir              string  `json:"dir"`
	InstalledAt      string  `json:"installedAt,omitempty"`
}

type state struct {
	Complete    bool      `json:"complete"`
	InstalledAt time.Time `json:"installedAt"`
	Version     string    `json:"version"`
	SrcHash     string    `json:"srcHash"`
	LockHash    string    `json:"lockHash"`
	UseGPU      bool      `json:"useGpu"`
	FFmpegDir   string    `json:"ffmpegDir"` // "" = ffmpeg from PATH
	FFmpeg      string    `json:"ffmpeg"`
	JSDir       string    `json:"jsDir"` // "" = node/deno from PATH
	JSRuntime   string    `json:"jsRuntime"`
}

// Manager owns <data>/clipengine and the engine process.
type Manager struct {
	dir string
	src fs.FS
	hc  *http.Client

	mu       sync.Mutex
	st       state
	cmd      *exec.Cmd
	group    *procGroup
	url      string
	token    string
	bridge   string
	phase    string
	message  string
	progress float64
	lastErr  string
	stopping bool
	booting  chan struct{}
	gpu      string
	gpuAt    time.Time
	disk     int64
	diskAt   time.Time
}

// New returns a manager for dir. src holds app/, requirements.lock and VERSION.
func New(dir string, src fs.FS, hc *http.Client) *Manager {
	if hc == nil {
		hc = &http.Client{}
	}
	m := &Manager{dir: dir, src: src, hc: hc}
	if b, err := os.ReadFile(m.statePath()); err == nil {
		_ = json.Unmarshal(b, &m.st)
	}
	return m
}

func (m *Manager) path(parts ...string) string {
	return filepath.Join(append([]string{m.dir}, parts...)...)
}
func (m *Manager) statePath() string { return m.path("state.json") }

// srcDir is the folder of the current engine source.
func (m *Manager) srcDir() string {
	m.mu.Lock()
	h := m.st.SrcHash
	m.mu.Unlock()
	if h == "" {
		return m.path("src")
	}
	return m.srcDirFor(h)
}
func (m *Manager) dataDir() string { return m.path("data") }

func exe(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func (m *Manager) venvPython() string {
	if runtime.GOOS == "windows" {
		return m.path("venv", "Scripts", "python.exe")
	}
	return m.path("venv", "bin", "python")
}

func (m *Manager) venvBin() string {
	if runtime.GOOS == "windows" {
		return m.path("venv", "Scripts")
	}
	return m.path("venv", "bin")
}

func (m *Manager) saveState() error {
	b, _ := json.MarshalIndent(m.st, "", "  ")
	if err := os.MkdirAll(m.dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(m.statePath(), b, 0o644)
}

// SetBridge sets the URL of the studio's LLM bridge (POST, bearer token).
func (m *Manager) SetBridge(url string) {
	m.mu.Lock()
	m.bridge = url
	m.mu.Unlock()
}

// CheckToken reports whether tok is the token of the running engine.
func (m *Manager) CheckToken(tok string) bool {
	m.mu.Lock()
	want := m.token
	m.mu.Unlock()
	return want != "" && subtle.ConstantTimeCompare([]byte(tok), []byte(want)) == 1
}

// Version is the engine version inside this program.
func (m *Manager) Version() string {
	if m.src == nil {
		return ""
	}
	b, err := fs.ReadFile(m.src, "VERSION")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// Supported reports whether this OS and CPU can run the engine.
func Supported() bool {
	_, ok := uvAsset()
	return ok
}

// Installed reports whether the install finished.
func (m *Manager) Installed() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.installedLocked()
}

func (m *Manager) installedLocked() bool {
	if !m.st.Complete {
		return false
	}
	_, err := os.Stat(m.venvPython())
	return err == nil
}

// URL is the base URL of the running engine ("" when it does not run).
func (m *Manager) URL() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.phase != "running" {
		return ""
	}
	return m.url
}

// Status returns the current state.
func (m *Manager) Status() Status {
	gpu := m.detectGPU()
	disk := m.diskUsage()
	m.mu.Lock()
	defer m.mu.Unlock()
	s := Status{
		Supported: Supported(), Installed: m.installedLocked(), Phase: m.phase, Version: m.Version(),
		Message: m.message, Progress: m.progress, Error: m.lastErr, GPU: gpu, UseGPU: m.st.UseGPU,
		FFmpeg: m.st.FFmpeg, JSRuntime: m.st.JSRuntime, DiskBytes: disk, Dir: m.dir,
	}
	if m.st.Complete {
		s.InstalledVersion = m.st.Version
		s.InstalledAt = m.st.InstalledAt.UTC().Format(time.RFC3339)
	}
	if m.phase == "running" {
		s.Running = true
		s.URL = m.url
	}
	if s.Phase == "" {
		if s.Installed {
			s.Phase = "stopped"
		}
	}
	return s
}

// detectGPU returns the name of an NVIDIA GPU (cached for 10 minutes).
func (m *Manager) detectGPU() string {
	m.mu.Lock()
	if time.Since(m.gpuAt) < 10*time.Minute {
		g := m.gpu
		m.mu.Unlock()
		return g
	}
	m.gpuAt = time.Now()
	m.mu.Unlock()
	bin, err := exec.LookPath("nvidia-smi")
	if err != nil && runtime.GOOS == "windows" {
		if p := filepath.Join(os.Getenv("SystemRoot"), "System32", "nvidia-smi.exe"); fileExists(p) {
			bin, err = p, nil
		}
	}
	name := ""
	if err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		out, err := exec.CommandContext(ctx, bin, "--query-gpu=name", "--format=csv,noheader").Output()
		cancel()
		if err == nil {
			name = strings.TrimSpace(strings.SplitN(string(out), "\n", 2)[0])
		}
	}
	m.mu.Lock()
	m.gpu = name
	m.mu.Unlock()
	return name
}

func (m *Manager) diskUsage() int64 {
	m.mu.Lock()
	if time.Since(m.diskAt) < time.Minute {
		d := m.disk
		m.mu.Unlock()
		return d
	}
	m.diskAt = time.Now()
	m.mu.Unlock()
	var total int64
	_ = filepath.WalkDir(m.dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if fi, err := d.Info(); err == nil {
				total += fi.Size()
			}
		}
		return nil
	})
	m.mu.Lock()
	m.disk = total
	m.mu.Unlock()
	return total
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// ---------------------------------------------------------------------------
// source (embedded) and lock file
// ---------------------------------------------------------------------------

func skipSrc(p string) bool {
	return strings.Contains(p, "__pycache__") || strings.HasSuffix(p, ".pyc") || strings.Contains(p, "graphify-out")
}

// srcHash is the SHA-256 of every embedded file (path + content).
func (m *Manager) srcHash() (string, error) {
	if m.src == nil {
		return "", errors.New("no engine source in this build")
	}
	var files []string
	err := fs.WalkDir(m.src, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && !skipSrc(p) {
			files = append(files, p)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if len(files) == 0 {
		return "", errors.New("no engine source in this build")
	}
	sort.Strings(files)
	h := sha256.New()
	for _, f := range files {
		b, err := fs.ReadFile(m.src, f)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(h, "%s\x00%d\x00", f, len(b))
		h.Write(b)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (m *Manager) lockHash() string {
	b, err := fs.ReadFile(m.src, "requirements.lock")
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// syncSource writes the embedded source to <dir>/src-<hash> when this
// program brings a new engine version. Each version gets its own folder, so
// an update never replaces files that a running engine still uses; older
// folders are removed when they are free.
func (m *Manager) syncSource() error {
	h, err := m.srcHash()
	if err != nil {
		return err
	}
	dir := m.srcDirFor(h)
	if !fileExists(filepath.Join(dir, "app")) {
		next := dir + ".new"
		_ = os.RemoveAll(next)
		err = fs.WalkDir(m.src, ".", func(p string, d fs.DirEntry, err error) error {
			if err != nil || p == "." || skipSrc(p) {
				return err
			}
			dst := filepath.Join(next, filepath.FromSlash(p))
			if d.IsDir() {
				return os.MkdirAll(dst, 0o755)
			}
			b, err := fs.ReadFile(m.src, p)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return err
			}
			return os.WriteFile(dst, b, 0o644)
		})
		if err != nil {
			_ = os.RemoveAll(next)
			return fmt.Errorf("write engine source: %w", err)
		}
		_ = os.RemoveAll(dir)
		if err := os.Rename(next, dir); err != nil {
			_ = os.RemoveAll(next)
			return fmt.Errorf("write engine source: %w", err)
		}
	}
	m.mu.Lock()
	m.st.SrcHash = h
	m.mu.Unlock()
	// Remove the folders of older versions (a folder in use stays until later).
	if entries, err := os.ReadDir(m.dir); err == nil {
		for _, e := range entries {
			if e.IsDir() && strings.HasPrefix(e.Name(), "src") && filepath.Join(m.dir, e.Name()) != dir {
				_ = os.RemoveAll(filepath.Join(m.dir, e.Name()))
			}
		}
	}
	return nil
}

func (m *Manager) srcDirFor(hash string) string {
	if len(hash) > 12 {
		hash = hash[:12]
	}
	return m.path("src-" + hash)
}

// ---------------------------------------------------------------------------
// process
// ---------------------------------------------------------------------------

// Kick starts the engine in the background when it is installed.
func (m *Manager) Kick() {
	if !m.Installed() {
		return
	}
	go func() {
		if err := m.Start(context.Background()); err != nil && !errors.Is(err, ErrNotInstalled) {
			log.Printf("clip engine: %v", err)
		}
	}()
}

// EnsureRunning starts the engine if needed and returns its URL.
func (m *Manager) EnsureRunning(ctx context.Context) (string, error) {
	if u := m.URL(); u != "" {
		return u, nil
	}
	if err := m.Start(ctx); err != nil {
		return "", err
	}
	if u := m.URL(); u != "" {
		return u, nil
	}
	return "", errors.New("the built-in clip engine did not start")
}

// Start runs the engine (no-op when it runs). It syncs the source first and
// re-installs the Python packages when this program brings new ones.
func (m *Manager) Start(ctx context.Context) error {
	m.mu.Lock()
	if m.cmd != nil && m.phase == "running" {
		m.mu.Unlock()
		return nil
	}
	if m.phase == "installing" {
		m.mu.Unlock()
		return errors.New("the clip engine is being installed - wait until the install ends")
	}
	if ch := m.booting; ch != nil {
		m.mu.Unlock()
		select {
		case <-ch:
		case <-ctx.Done():
			return ctx.Err()
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.phase == "running" {
			return nil
		}
		return errors.New(firstNonEmpty(m.lastErr, "the clip engine did not start"))
	}
	if !m.installedLocked() {
		m.mu.Unlock()
		return ErrNotInstalled
	}
	ch := make(chan struct{})
	m.booting = ch
	m.phase, m.message, m.lastErr, m.progress = "starting", "Starting the clip engine", "", 0
	m.mu.Unlock()

	err := m.boot()

	m.mu.Lock()
	m.booting = nil
	close(ch)
	if err != nil {
		m.phase, m.lastErr, m.message = "error", err.Error(), ""
	}
	m.mu.Unlock()
	return err
}

func (m *Manager) boot() error {
	if err := m.syncSource(); err != nil {
		return err
	}
	m.mu.Lock()
	installed := m.st.LockHash
	m.mu.Unlock()
	if lh := m.lockHash(); lh != installed {
		m.setPhase("updating", "Updating the clip engine packages", 0)
		logw := m.openLog("install.log")
		err := m.installPackages(context.Background(), logw, func(p float64, msg string) { m.setPhase("updating", msg, p) })
		logw.Close()
		if err != nil {
			return fmt.Errorf("update the clip engine packages: %w", err)
		}
		m.mu.Lock()
		m.st.LockHash = lh
		m.mu.Unlock()
	}
	m.mu.Lock()
	m.st.Version = m.Version()
	_ = m.saveState()
	m.mu.Unlock()
	m.setPhase("starting", "Starting the clip engine", 0)
	return m.spawn()
}

func (m *Manager) setPhase(phase, msg string, p float64) {
	m.mu.Lock()
	m.phase, m.message, m.progress = phase, msg, p
	m.mu.Unlock()
}

func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

func randomToken() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// env is the environment of the engine and of the install commands.
func (m *Manager) env(token string) []string {
	drop := map[string]bool{"PATH": true, "PYTHONPATH": true, "PYTHONHOME": true, "PYTHONPYCACHEPREFIX": true, "VIRTUAL_ENV": true, "HF_HOME": true,
		"KCE_DATA_DIR": true, "KCE_LLM_URL": true, "KCE_LLM_TOKEN": true, "KCE_WHISPER_DEVICE": true, "KCE_WHISPER_MODEL": true}
	var out []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		ku := strings.ToUpper(k)
		if drop[ku] || strings.HasPrefix(ku, "YTA_") || strings.HasPrefix(ku, "UV_") {
			continue
		}
		out = append(out, kv)
	}
	m.mu.Lock()
	st, bridge := m.st, m.bridge
	m.mu.Unlock()
	var paths []string
	if st.FFmpegDir != "" {
		paths = append(paths, st.FFmpegDir)
	}
	if st.JSDir != "" {
		paths = append(paths, st.JSDir)
	}
	paths = append(paths, m.venvBin(), os.Getenv("PATH"))
	device := "cpu"
	if st.UseGPU {
		device = "auto"
	}
	out = append(out,
		"PATH="+strings.Join(paths, string(os.PathListSeparator)),
		"VIRTUAL_ENV="+m.path("venv"),
		"KCE_DATA_DIR="+m.dataDir(),
		"HF_HOME="+m.path("hf"),
		"HF_HUB_DISABLE_TELEMETRY=1",
		"HF_HUB_DISABLE_SYMLINKS_WARNING=1",
		"PYTHONUTF8=1",
		"PYTHONIOENCODING=utf-8",
		"PYTHONUNBUFFERED=1",
		"PYTHONPYCACHEPREFIX="+m.path("cache", "pycache"), // keep the source folders clean
		"KCE_WHISPER_DEVICE="+device,
	)
	if token != "" && bridge != "" {
		out = append(out, "KCE_LLM_URL="+bridge, "KCE_LLM_TOKEN="+token)
	}
	return out
}

func (m *Manager) openLog(name string) *os.File {
	p := m.path("logs", name)
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	flag := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	if fi, err := os.Stat(p); err == nil && fi.Size() > maxLogBytes {
		flag = os.O_CREATE | os.O_WRONLY | os.O_TRUNC
	}
	f, err := os.OpenFile(p, flag, 0o644)
	if err != nil {
		f, _ = os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	}
	fmt.Fprintf(f, "\n===== %s =====\n", time.Now().Format(time.RFC3339))
	return f
}

func (m *Manager) spawn() error {
	port, err := freePort()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(m.dataDir(), 0o755); err != nil {
		return err
	}
	token := randomToken()
	cmd := exec.Command(m.venvPython(), "-m", "app.main", "--host", "127.0.0.1", "--port", strconv.Itoa(port))
	cmd.Dir = m.srcDir()
	cmd.Env = m.env(token)
	logw := m.openLog("engine.log")
	cmd.Stdout, cmd.Stderr = logw, logw
	prepareCmd(cmd)
	if err := cmd.Start(); err != nil {
		logw.Close()
		return fmt.Errorf("start the clip engine: %w", err)
	}
	group, err := attach(cmd)
	if err != nil {
		log.Printf("clip engine: process group: %v", err)
	}
	url := "http://127.0.0.1:" + strconv.Itoa(port)
	exited := make(chan struct{})
	m.mu.Lock()
	m.cmd, m.group, m.url, m.token, m.stopping = cmd, group, url, token, false
	m.mu.Unlock()
	go func() {
		werr := cmd.Wait()
		logw.Close()
		close(exited)
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.cmd != cmd {
			return
		}
		m.cmd, m.group, m.url, m.token = nil, nil, "", ""
		if m.stopping {
			m.phase = "stopped"
			return
		}
		m.phase = "error"
		m.lastErr = "The clip engine stopped: " + firstNonEmpty(lastLine(m.path("logs", "engine.log")), fmt.Sprint(werr))
	}()

	deadline := time.Now().Add(healthWait)
	for time.Now().Before(deadline) {
		select {
		case <-exited:
			return errors.New("the clip engine stopped during start: " + firstNonEmpty(lastLine(m.path("logs", "engine.log")), "see the engine log"))
		case <-time.After(500 * time.Millisecond):
		}
		if m.healthy(url) {
			m.mu.Lock()
			if m.cmd == cmd {
				m.phase, m.message, m.progress = "running", "", 0
			}
			m.mu.Unlock()
			return nil
		}
	}
	m.Stop()
	return errors.New("the clip engine did not answer within 2 minutes - see the engine log")
}

func (m *Manager) healthy(url string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url+"/api/health", nil)
	resp, err := m.hc.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

// Stop ends the engine and every process it started.
func (m *Manager) Stop() {
	m.mu.Lock()
	cmd, group := m.cmd, m.group
	if cmd == nil {
		if m.phase == "running" || m.phase == "starting" {
			m.phase = "stopped"
		}
		m.mu.Unlock()
		return
	}
	m.stopping = true
	m.mu.Unlock()
	group.kill(cmd)
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		m.mu.Lock()
		gone := m.cmd != cmd
		m.mu.Unlock()
		if gone {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	m.mu.Lock()
	if m.cmd == cmd {
		m.cmd, m.group, m.url, m.token, m.phase = nil, nil, "", "", "stopped"
	}
	m.mu.Unlock()
}

// Remove deletes the installed engine. With keepClips the made clips stay.
func (m *Manager) Remove(keepClips bool) error {
	m.Stop()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.phase == "installing" || m.booting != nil {
		return errors.New("the clip engine is busy - try again in a moment")
	}
	if entries, err := os.ReadDir(m.dir); err == nil {
		for _, e := range entries {
			if e.IsDir() && strings.HasPrefix(e.Name(), "src") {
				_ = os.RemoveAll(filepath.Join(m.dir, e.Name()))
			}
		}
	}
	for _, d := range []string{"uv", "python", "venv", "tools", "hf", "downloads", "cache"} {
		if err := os.RemoveAll(m.path(d)); err != nil {
			return err
		}
	}
	if !keepClips {
		_ = os.RemoveAll(m.dataDir())
	}
	_ = os.Remove(m.statePath())
	m.st = state{}
	m.phase, m.message, m.lastErr = "", "", ""
	m.diskAt = time.Time{}
	return nil
}

// LogTail returns the last n lines of the engine and install logs.
func (m *Manager) LogTail(n int) map[string]string {
	return map[string]string{
		"engine":  tail(m.path("logs", "engine.log"), n),
		"install": tail(m.path("logs", "install.log"), n),
	}
}

func tail(p string, n int) string {
	f, err := os.Open(p)
	if err != nil {
		return ""
	}
	defer f.Close()
	const max = 256 << 10
	if fi, err := f.Stat(); err == nil && fi.Size() > max {
		_, _ = f.Seek(fi.Size()-max, io.SeekStart)
	}
	b, _ := io.ReadAll(f)
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

func lastLine(p string) string {
	t := tail(p, 30)
	lines := strings.Split(t, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if l := strings.TrimSpace(lines[i]); l != "" && !strings.HasPrefix(l, "=====") {
			if len(l) > 300 {
				l = l[:300]
			}
			return l
		}
	}
	return ""
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// runLogged runs a command, writes its output to logw and reports every
// output line. On failure the error has the last lines of the output.
func runLogged(ctx context.Context, logw io.Writer, env []string, dir string, onLine func(string), name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env, cmd.Dir = env, dir
	pr, pw := io.Pipe()
	cmd.Stdout, cmd.Stderr = pw, pw
	fmt.Fprintf(logw, "$ %s %s\n", path.Base(filepath.ToSlash(name)), strings.Join(args, " "))
	if err := cmd.Start(); err != nil {
		pw.Close()
		return err
	}
	var last []string
	done := make(chan struct{})
	go func() {
		defer close(done)
		sc := bufio.NewScanner(pr)
		sc.Buffer(make([]byte, 64<<10), 1<<20)
		for sc.Scan() {
			line := strings.TrimRight(sc.Text(), "\r")
			fmt.Fprintln(logw, line)
			if t := strings.TrimSpace(line); t != "" {
				last = append(last, t)
				if len(last) > 6 {
					last = last[1:]
				}
				if onLine != nil {
					onLine(t)
				}
			}
		}
		_, _ = io.Copy(io.Discard, pr)
	}()
	err := cmd.Wait()
	pw.Close()
	<-done
	if err != nil {
		var buf bytes.Buffer
		for _, l := range last {
			buf.WriteString(l + " | ")
		}
		return fmt.Errorf("%s failed: %v: %s", path.Base(filepath.ToSlash(name)), err, strings.TrimSuffix(buf.String(), " | "))
	}
	return nil
}
