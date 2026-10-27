package creative

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif" // DecodeConfig support
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	_ "golang.org/x/image/webp" // DecodeConfig support

	"kleos/internal/analysis"
	"kleos/internal/model"
)

// randomID returns n random bytes as hex.
func randomID(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		// crypto/rand never fails on supported platforms; fall back to time.
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

// randomSeed returns a non-negative seed that fits in 48 bits (safe in JSON
// numbers and accepted by every sampler).
func randomSeed() int64 {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return time.Now().UnixNano() & (1<<48 - 1)
	}
	var v int64
	for _, x := range b[:6] {
		v = v<<8 | int64(x)
	}
	return v
}

// mediaExt maps a sniffed content type to a file extension.
func mediaExt(b []byte, fallback string) string {
	switch ct := http.DetectContentType(b); {
	case strings.HasPrefix(ct, "image/jpeg"):
		return ".jpg"
	case strings.HasPrefix(ct, "image/png"):
		return ".png"
	case strings.HasPrefix(ct, "image/webp"):
		return ".webp"
	case strings.HasPrefix(ct, "image/gif"):
		return ".gif"
	case strings.HasPrefix(ct, "video/mp4"):
		return ".mp4"
	case strings.HasPrefix(ct, "video/webm"):
		return ".webm"
	}
	return fallback
}

// newMediaPath allocates MediaDir/generated/<yyyymmdd>/<random><ext> and
// returns the absolute path and the slash-separated path relative to MediaDir.
func newMediaPath(mediaDir, ext string) (abs, rel string, err error) {
	if mediaDir == "" {
		return "", "", errors.New("creative: media dir not configured")
	}
	day := time.Now().Format("20060102")
	rel = path.Join("generated", day, randomID(8)+ext)
	abs = filepath.Join(mediaDir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return "", "", fmt.Errorf("creative: create media dir: %w", err)
	}
	return abs, rel, nil
}

// writeFileAtomic writes data to a temp file next to dst and renames it.
func writeFileAtomic(dst string, data []byte) error {
	return writeStreamAtomic(dst, bytes.NewReader(data))
}

func writeStreamAtomic(dst string, r io.Reader) error {
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, err = io.Copy(tmp, r)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(name, dst)
	}
	if err != nil {
		_ = os.Remove(name)
	}
	return err
}

// mediaURL is the served URL of a file relative to MediaDir.
func mediaURL(rel string) string { return "/media/" + strings.TrimPrefix(rel, "/") }

// saveThumbnail converts raw image bytes to the 1280x720 JPEG thumbnail
// format and stores it under MediaDir/generated.
func saveThumbnail(mediaDir string, raw []byte, provider, mdl, prompt string) (model.GeneratedImage, error) {
	if len(raw) == 0 {
		return model.GeneratedImage{}, errors.New("creative: empty image")
	}
	out, err := analysis.ToThumbnailJPEG(raw)
	if err != nil {
		return model.GeneratedImage{}, fmt.Errorf("creative: convert to thumbnail: %w", err)
	}
	if len(out) == 0 {
		out = raw
	}
	w, h := 0, 0
	if c, _, err := image.DecodeConfig(bytes.NewReader(out)); err == nil {
		w, h = c.Width, c.Height
	} else {
		return model.GeneratedImage{}, fmt.Errorf("creative: provider returned an unreadable image: %w", err)
	}
	abs, rel, err := newMediaPath(mediaDir, mediaExt(out, ".jpg"))
	if err != nil {
		return model.GeneratedImage{}, err
	}
	if err := writeFileAtomic(abs, out); err != nil {
		return model.GeneratedImage{}, fmt.Errorf("creative: save image: %w", err)
	}
	return model.GeneratedImage{
		File:     rel,
		URL:      mediaURL(rel),
		Width:    w,
		Height:   h,
		Provider: provider,
		Model:    mdl,
		Prompt:   prompt,
	}, nil
}

// resolveMediaURL maps "/media/<rel>" to an absolute path inside mediaDir
// (rejecting path traversal). ok is false for other values.
func resolveMediaURL(mediaDir, v string) (string, bool) {
	if mediaDir == "" || !strings.HasPrefix(v, "/media/") {
		return "", false
	}
	rel := path.Clean(strings.TrimPrefix(v, "/media/"))
	if rel == "." || strings.HasPrefix(rel, "..") || path.IsAbs(rel) {
		return "", false
	}
	return filepath.Join(mediaDir, filepath.FromSlash(rel)), true
}

// ---------------------------------------------------------------------------
// HTTP helpers
// ---------------------------------------------------------------------------

// httpError is a non-2xx response.
type httpError struct {
	Status int
	Body   string
}

func (e *httpError) Error() string {
	if e.Body == "" {
		return fmt.Sprintf("HTTP %d", e.Status)
	}
	return fmt.Sprintf("HTTP %d: %s", e.Status, e.Body)
}

// isConnError reports whether err means the server could not be reached.
func isConnError(err error) bool {
	var op *net.OpError
	if errors.As(err, &op) && op.Op == "dial" {
		return true
	}
	var dns *net.DNSError
	return errors.As(err, &dns)
}

// offlineErr wraps a connection error with ErrOffline.
func offlineErr(service, base string, err error) error {
	if isConnError(err) {
		return fmt.Errorf("%w: %s at %s is not reachable", ErrOffline, service, base)
	}
	return fmt.Errorf("creative: %s: %w", service, err)
}

// getJSON GETs u and decodes the JSON response into out.
func getJSON(ctx context.Context, hc *http.Client, u string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	return doJSON(hc, req, out)
}

// postJSON POSTs body as JSON to u and decodes the response into out.
func postJSON(ctx context.Context, hc *http.Client, u string, body, out any, header http.Header) error {
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(b))
	if err != nil {
		return err
	}
	for k, vs := range header {
		for _, v := range vs {
			req.Header.Add(k, v)
		}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	return doJSON(hc, req, out)
}

// doJSON executes req; non-2xx answers become *httpError with a short body.
func doJSON(hc *http.Client, req *http.Request, out any) error {
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := readLimited(resp.Body, maxJSONBytes)
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return &httpError{Status: resp.StatusCode, Body: truncate(string(body), 600)}
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("decode response: %w (body %q)", err, truncate(string(body), 200))
	}
	return nil
}

// getBytes downloads u (limited to limit bytes).
func getBytes(ctx context.Context, hc *http.Client, u string, limit int64) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, "", err
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		b, _ := readLimited(resp.Body, 4096)
		return nil, "", &httpError{Status: resp.StatusCode, Body: truncate(string(b), 300)}
	}
	b, err := readLimited(resp.Body, limit)
	return b, resp.Header.Get("Content-Type"), err
}

// isLoopback reports whether rawURL points to this machine.
func isLoopback(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	h := u.Hostname()
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// keyHint masks a secret for display ("...a1B2").
func keyHint(key string) string {
	if len(key) < 8 {
		return ""
	}
	return "..." + key[len(key)-4:]
}
