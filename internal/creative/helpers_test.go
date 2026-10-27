package creative

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"kleos/internal/model"
)

func TestMain(m *testing.M) {
	comfyPollInterval = 100 * time.Millisecond
	assetStudioPoll = 50 * time.Millisecond
	os.Exit(m.Run())
}

// pngBytes returns a small solid PNG.
func pngBytes(t testing.TB, w, h int, c color.Color) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// usageLog collects recorded usage events.
type usageLog struct {
	mu     sync.Mutex
	events []model.AIUsageEvent
}

func (u *usageLog) record(ev model.AIUsageEvent) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.events = append(u.events, ev)
}

func (u *usageLog) all() []model.AIUsageEvent {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]model.AIUsageEvent(nil), u.events...)
}

// newTestService builds a service with temp dirs and the given provider configs.
func newTestService(t *testing.T, cfg Config, providers map[string]model.AIProviderConfig) (*Service, *usageLog) {
	t.Helper()
	log := &usageLog{}
	if cfg.MediaDir == "" {
		cfg.MediaDir = t.TempDir()
	}
	if cfg.WorkflowsDir == "" {
		cfg.WorkflowsDir = t.TempDir()
	}
	cfg.ProviderConfig = func(id string) model.AIProviderConfig { return providers[id] }
	cfg.RecordUsage = log.record
	return New(cfg), log
}

// checkSaved verifies a GeneratedImage points to an existing file.
func checkSaved(t *testing.T, mediaDir string, g model.GeneratedImage) {
	t.Helper()
	if !strings.HasPrefix(g.File, "generated/") || strings.Contains(g.File, `\`) {
		t.Errorf("File = %q, want generated/<date>/<name> with forward slashes", g.File)
	}
	if g.URL != "/media/"+g.File {
		t.Errorf("URL = %q, want /media/%s", g.URL, g.File)
	}
	if g.Width <= 0 || g.Height <= 0 {
		t.Errorf("size = %dx%d", g.Width, g.Height)
	}
	if _, err := os.Stat(filepath.Join(mediaDir, filepath.FromSlash(g.File))); err != nil {
		t.Errorf("saved file missing: %v", err)
	}
}
