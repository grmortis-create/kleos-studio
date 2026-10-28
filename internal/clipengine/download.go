package clipengine

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var hex64 = regexp.MustCompile(`(?i)\b[0-9a-f]{64}\b`)

// fetchChecksum reads a checksum file and returns the SHA-256 for name.
// It accepts "<hash>", "<hash>  name", "<hash> *name" and multi-line lists.
func fetchChecksum(ctx context.Context, hc *http.Client, url, name string) (string, error) {
	b, err := getSmall(ctx, hc, url, 1<<20)
	if err != nil {
		return "", fmt.Errorf("checksum %s: %w", url, err)
	}
	return parseChecksum(string(b), name)
}

func parseChecksum(text, name string) (string, error) {
	lines := strings.Split(strings.ReplaceAll(text, "\r", ""), "\n")
	var only []string
	for _, l := range lines {
		h := hex64.FindString(l)
		if h == "" {
			continue
		}
		only = append(only, strings.ToLower(h))
		rest := strings.TrimSpace(strings.Replace(l, h, "", 1))
		rest = strings.TrimPrefix(rest, "*")
		if name != "" && (rest == name || path.Base(rest) == name) {
			return strings.ToLower(h), nil
		}
	}
	if len(only) == 1 {
		return only[0], nil
	}
	return "", fmt.Errorf("no checksum for %s", name)
}

func getSmall(ctx context.Context, hc *http.Client, url string, limit int64) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "KleosStudio-ClipEngine")
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, limit))
}

// download saves url to dst and checks its SHA-256 (when want is set).
// progress gets the downloaded and total bytes (total may be 0).
func download(ctx context.Context, hc *http.Client, url, dst, want string, progress func(done, total int64)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "KleosStudio-ClipEngine")
	resp, err := hc.Do(req)
	if err != nil {
		return fmt.Errorf("download %s: %w", path.Base(url), err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: HTTP %d", path.Base(url), resp.StatusCode)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp := dst + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	h := sha256.New()
	pr := &progressReader{r: resp.Body, total: resp.ContentLength, fn: progress}
	_, err = io.Copy(io.MultiWriter(f, h), pr)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return fmt.Errorf("download %s: %w", path.Base(url), err)
	}
	if want != "" {
		if got := hex.EncodeToString(h.Sum(nil)); !strings.EqualFold(got, want) {
			os.Remove(tmp)
			return fmt.Errorf("download %s: checksum mismatch", path.Base(url))
		}
	}
	os.Remove(dst)
	return os.Rename(tmp, dst)
}

type progressReader struct {
	r     io.Reader
	done  int64
	total int64
	last  time.Time
	fn    func(done, total int64)
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	p.done += int64(n)
	if p.fn != nil && (time.Since(p.last) > 300*time.Millisecond || err == io.EOF) {
		p.last = time.Now()
		p.fn(p.done, p.total)
	}
	return n, err
}

// extractFiles copies the archive entries whose base name is in want into
// dir (flat). It returns an error when one of them is missing.
func extractFiles(archive, dir string, want ...string) error {
	need := map[string]bool{}
	for _, w := range want {
		need[w] = true
	}
	found := map[string]bool{}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	save := func(name string, mode os.FileMode, r io.Reader) error {
		base := path.Base(strings.ReplaceAll(name, `\`, "/"))
		if !need[base] || found[base] {
			return nil
		}
		dst := filepath.Join(dir, base)
		f, err := os.OpenFile(dst+".part", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode|0o700)
		if err != nil {
			return err
		}
		if _, err := io.Copy(f, r); err != nil {
			f.Close()
			return err
		}
		if err := f.Close(); err != nil {
			return err
		}
		os.Remove(dst)
		if err := os.Rename(dst+".part", dst); err != nil {
			return err
		}
		found[base] = true
		return nil
	}
	var err error
	switch {
	case strings.HasSuffix(archive, ".zip"):
		err = walkZip(archive, save)
	case strings.HasSuffix(archive, ".tar.gz"), strings.HasSuffix(archive, ".tgz"):
		err = walkTarGz(archive, save)
	default:
		err = fmt.Errorf("unknown archive type: %s", filepath.Base(archive))
	}
	if err != nil {
		return err
	}
	for _, w := range want {
		if !found[w] {
			return fmt.Errorf("%s not found in %s", w, filepath.Base(archive))
		}
	}
	return nil
}

func walkZip(archive string, fn func(name string, mode os.FileMode, r io.Reader) error) error {
	zr, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer zr.Close()
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		err = fn(f.Name, f.Mode().Perm(), rc)
		rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func walkTarGz(archive string, fn func(name string, mode os.FileMode, r io.Reader) error) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		if err := fn(h.Name, os.FileMode(h.Mode).Perm(), tr); err != nil {
			return err
		}
	}
}
