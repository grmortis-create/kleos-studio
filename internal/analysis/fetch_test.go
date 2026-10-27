package analysis

import (
	"context"
	"errors"
	"image"
	"image/color"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// fakeYT serves i.ytimg.com-like paths (/vi/<id>/<file>.jpg) from a map and
// counts requests per path.
type fakeYT struct {
	mu          sync.Mutex
	files       map[string][]byte
	placeholder []byte
	hits        map[string]int
}

func (f *fakeYT) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.hits[r.URL.Path]++
	b, ok := f.files[r.URL.Path]
	f.mu.Unlock()
	if r.Header.Get("User-Agent") == "" {
		http.Error(w, "no user agent", http.StatusBadRequest)
		return
	}
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write(f.placeholder) // YouTube serves a grey 120x90 placeholder with the 404
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	_, _ = w.Write(b)
}

func (f *fakeYT) count(path string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.hits[path]
}

func (f *fakeYT) total() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, c := range f.hits {
		n += c
	}
	return n
}

// toSize resamples an image to w x h (test helper).
func toSize(src image.Image, w, h int) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	b := src.Bounds()
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			dst.Set(x, y, src.At(b.Min.X+x*b.Dx()/w, b.Min.Y+y*b.Dy()/h))
		}
	}
	return dst
}

// boxed builds a YouTube-style 4:3 letterboxed variant of a 16:9 frame.
func boxed(content image.Image, w, h int) *image.RGBA {
	img := solid(w, h, color.RGBA{0, 0, 0, 255})
	ch := w * 9 / 16
	top := (h - ch) / 2
	c := toSize(content, w, ch)
	for y := 0; y < ch; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, top+y, c.RGBAAt(x, y))
		}
	}
	return img
}

func newFakeYT(t *testing.T) (*fakeYT, *httptest.Server) {
	t.Helper()
	design := solid(1280, 720, color.RGBA{20, 30, 90, 255})
	drawText(t, design, "CUSTOM", 150, 200, 250, color.RGBA{255, 220, 0, 255})
	frameA := photoLike(1280, 720, 101)
	frameB := photoLike(1280, 720, 202)
	frameC := photoLike(1280, 720, 303)
	f := &fakeYT{hits: map[string]int{}, placeholder: encodeJPEG(t, solid(120, 90, color.RGBA{200, 200, 200, 255})), files: map[string][]byte{
		// Video AAAAAAAAAAA: no maxres, auto thumbnail = middle frame (hq2).
		"/vi/AAAAAAAAAAA/sddefault.jpg": encodeJPEG(t, boxed(frameB, 640, 480)),
		"/vi/AAAAAAAAAAA/hqdefault.jpg": encodeJPEG(t, boxed(frameB, 480, 360)),
		"/vi/AAAAAAAAAAA/hq1.jpg":       encodeJPEG(t, boxed(frameA, 480, 360)),
		"/vi/AAAAAAAAAAA/hq2.jpg":       encodeJPEG(t, boxed(frameB, 480, 360)),
		"/vi/AAAAAAAAAAA/hq3.jpg":       encodeJPEG(t, boxed(frameC, 480, 360)),
		// Video BBBBBBBBBBB: custom designed maxres.
		"/vi/BBBBBBBBBBB/maxresdefault.jpg": encodeJPEG(t, design),
		"/vi/BBBBBBBBBBB/hq1.jpg":           encodeJPEG(t, boxed(frameA, 480, 360)),
		"/vi/BBBBBBBBBBB/hq2.jpg":           encodeJPEG(t, boxed(frameB, 480, 360)),
		"/vi/BBBBBBBBBBB/hq3.jpg":           encodeJPEG(t, boxed(frameC, 480, 360)),
		// Video CCCCCCCCCCC: maxres "placeholder" served with 200, hq only.
		"/vi/CCCCCCCCCCC/maxresdefault.jpg": encodeJPEG(t, solid(120, 90, color.RGBA{90, 90, 90, 255})),
		"/vi/CCCCCCCCCCC/hqdefault.jpg":     encodeJPEG(t, boxed(design, 480, 360)),
		// Fallback image on another path.
		"/other/thumb.png": encodePNG(t, design),
	}}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return f, srv
}

func newTestAnalyzer(srv *httptest.Server, dir string) *ThumbAnalyzer {
	a := NewThumbAnalyzer(srv.Client(), dir)
	a.base = srv.URL + "/vi/"
	return a
}

func TestInspectVideo(t *testing.T) {
	f, srv := newFakeYT(t)
	ctx := context.Background()
	tests := []struct {
		id          string
		variant     string
		custom      bool
		known       bool
		letterboxed bool
		w, h        int
	}{
		{"AAAAAAAAAAA", VariantSD, false, true, true, 640, 360},
		{"BBBBBBBBBBB", VariantMaxRes, true, true, false, 1280, 720},
		{"CCCCCCCCCCC", VariantHQ, true, false, true, 480, 270}, // no frames: unknown
	}
	a := newTestAnalyzer(srv, t.TempDir())
	for _, tc := range tests {
		t.Run(tc.id, func(t *testing.T) {
			rep, err := a.InspectVideo(ctx, tc.id, "")
			if err != nil {
				t.Fatal(err)
			}
			m := rep.Image.Metrics
			if m.Variant != tc.variant || rep.Variant != tc.variant {
				t.Errorf("variant %q, want %q", m.Variant, tc.variant)
			}
			if m.CustomLikely != tc.custom || rep.CustomKnown != tc.known {
				t.Errorf("customLikely %v (known %v, frame distance %d), want %v", m.CustomLikely, rep.CustomKnown, rep.FrameDistance, tc.custom)
			}
			if rep.Letterboxed != tc.letterboxed || m.Width != tc.w || m.Height != tc.h {
				t.Errorf("letterboxed %v size %dx%d, want %v %dx%d", rep.Letterboxed, m.Width, m.Height, tc.letterboxed, tc.w, tc.h)
			}
			if !strings.HasPrefix(m.URL, srv.URL+"/vi/"+tc.id+"/") {
				t.Errorf("url %q", m.URL)
			}
		})
	}
	// The second pass is served from the disk cache, including the 404s.
	before := f.total()
	for _, tc := range tests {
		m, err := a.AnalyzeVideo(ctx, tc.id, "")
		if err != nil || m.Variant != tc.variant {
			t.Fatalf("cached %s: %v %+v", tc.id, err, m)
		}
	}
	if after := f.total(); after != before {
		t.Errorf("cached pass made %d requests, want 0", after-before)
	}
	// CachedImage returns the analyzed variant's bytes.
	b, err := a.CachedImage(ctx, "BBBBBBBBBBB")
	if err != nil || string(b) != string(f.files["/vi/BBBBBBBBBBB/maxresdefault.jpg"]) {
		t.Errorf("CachedImage: err %v, %d bytes", err, len(b))
	}
	// Invalidate forces a new download.
	if err := a.Invalidate("BBBBBBBBBBB"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.CachedImage(ctx, "BBBBBBBBBBB"); err != nil {
		t.Fatal(err)
	}
	if n := f.count("/vi/BBBBBBBBBBB/maxresdefault.jpg"); n != 2 {
		t.Errorf("maxres downloads after invalidate: %d, want 2", n)
	}
}

func TestInspectVideoFallbackAndErrors(t *testing.T) {
	f, srv := newFakeYT(t)
	a := newTestAnalyzer(srv, t.TempDir())
	ctx := context.Background()

	// Unknown video: all variants 404, fallback URL used.
	rep, err := a.InspectVideo(ctx, "ZZZZZZZZZZZ", srv.URL+"/other/thumb.png")
	if err != nil {
		t.Fatal(err)
	}
	if rep.Variant != VariantGenerated || rep.Image.Metrics.Width != 1280 || rep.Image.Metrics.TextCoverage == 0 {
		t.Errorf("fallback: variant %q metrics %+v", rep.Variant, rep.Image.Metrics)
	}
	if rep.CustomKnown {
		t.Error("no frames exist, CustomKnown must be false")
	}
	if f.count("/other/thumb.png") != 1 {
		t.Errorf("fallback hits %d", f.count("/other/thumb.png"))
	}

	// Invalid id with a fallback works; without one it fails.
	if _, err := a.AnalyzeVideo(ctx, "not-an-id", srv.URL+"/other/thumb.png"); err != nil {
		t.Errorf("invalid id + fallback: %v", err)
	}
	if _, err := a.AnalyzeVideo(ctx, "not-an-id", ""); err == nil {
		t.Error("invalid id without fallback: expected error")
	}
	// Unknown video without fallback: ErrThumbnailNotFound.
	if _, err := a.AnalyzeVideo(ctx, "YYYYYYYYYYY", ""); !errors.Is(err, ErrThumbnailNotFound) {
		t.Errorf("unknown video: %v, want ErrThumbnailNotFound", err)
	}
	// Broken fallback URL.
	if _, err := a.AnalyzeVideo(ctx, "XXXXXXXXXXX", "ftp://example.com/a.jpg"); err == nil {
		t.Error("ftp fallback: expected error")
	}
	// Canceled context.
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	b := newTestAnalyzer(srv, "") // no disk cache
	if _, err := b.AnalyzeVideo(cctx, "BBBBBBBBBBB", ""); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled: %v", err)
	}
}

func TestInspectVideoConcurrent(t *testing.T) {
	_, srv := newFakeYT(t)
	a := newTestAnalyzer(srv, t.TempDir())
	var wg sync.WaitGroup
	errs := make(chan error, 24)
	for i := 0; i < 24; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			id := []string{"AAAAAAAAAAA", "BBBBBBBBBBB", "CCCCCCCCCCC"}[i%3]
			if _, err := a.AnalyzeVideo(context.Background(), id, ""); err != nil {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	// No temp files left behind.
	left, _ := filepath.Glob(filepath.Join(a.cacheDir, "*.tmp"))
	if len(left) != 0 {
		t.Errorf("temp files left: %v", left)
	}
}

func TestAnalyzeBytes(t *testing.T) {
	a := NewThumbAnalyzer(nil, "")
	frame := photoLike(1280, 720, 5)
	hq := encodeJPEG(t, boxed(frame, 480, 360))
	tests := []struct {
		variant string
		w, h    int
		custom  bool
	}{
		{VariantHQ, 480, 270, true},
		{"hq2", 480, 270, false},
		{VariantGenerated, 480, 360, true},
	}
	for _, tc := range tests {
		m, err := a.AnalyzeBytes(hq, tc.variant)
		if err != nil {
			t.Fatal(err)
		}
		if m.Width != tc.w || m.Height != tc.h || m.CustomLikely != tc.custom || m.Variant != tc.variant {
			t.Errorf("%s: %dx%d custom %v variant %q", tc.variant, m.Width, m.Height, m.CustomLikely, m.Variant)
		}
	}
	if _, err := a.AnalyzeBytes([]byte("nope"), VariantHQ); err == nil {
		t.Error("garbage: expected error")
	}
}

func TestVariantFromURL(t *testing.T) {
	tests := map[string]string{
		"https://i.ytimg.com/vi/abc/maxresdefault.jpg":   VariantMaxRes,
		"https://i.ytimg.com/vi/abc/hq720.jpg?sqp=x":     VariantMaxRes,
		"https://i.ytimg.com/vi/abc/sddefault.jpg":       VariantSD,
		"https://i.ytimg.com/vi/abc/hqdefault.jpg":       VariantHQ,
		"https://i.ytimg.com/vi_webp/abc/mqdefault.webp": VariantMQ,
		"https://i.ytimg.com/vi/abc/default.jpg":         VariantDefault,
		"https://example.com/my-thumb.png":               VariantGenerated,
		"::bad::":                                        VariantGenerated,
	}
	for in, want := range tests {
		if got := variantFromURL(in); got != want {
			t.Errorf("variantFromURL(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCacheWriteAtomic(t *testing.T) {
	dir := t.TempDir()
	a := NewThumbAnalyzer(nil, filepath.Join(dir, "nested", "cache"))
	a.writeCache("x_hq.jpg", []byte("abc"))
	b, ok := a.readCache("x_hq.jpg")
	if !ok || string(b) != "abc" {
		t.Fatalf("readCache: %q %v", b, ok)
	}
	a.CacheTTL = 0 // zero TTL: nothing is fresh
	if _, ok := a.readCache("x_hq.jpg"); ok {
		t.Error("expired entry returned")
	}
	if _, err := os.Stat(filepath.Join(dir, "nested", "cache", "x_hq.jpg")); err != nil {
		t.Error(err)
	}
}

func TestThumbAnalyzerZeroValue(t *testing.T) {
	_, srv := newFakeYT(t)
	var a ThumbAnalyzer // no cache, default client, no limit
	a.base = srv.URL + "/vi/"
	m, err := a.AnalyzeVideo(context.Background(), "BBBBBBBBBBB", "")
	if err != nil || m.Variant != VariantMaxRes {
		t.Fatalf("zero value: %v %+v", err, m)
	}
}

func TestWorkFrameLargeImage(t *testing.T) {
	big := photoLike(2600, 1800, 8) // 4.7 MP: pre-shrunk path
	m := AnalyzeImage(big)
	if m.Width != 2600 || m.Height != 1800 || len(m.DominantColors) == 0 {
		t.Errorf("large image metrics %+v", m)
	}
	small := image.NewRGBA(image.Rect(0, 0, 1300, 900))
	for y := 0; y < 900; y++ {
		for x := 0; x < 1300; x++ {
			small.Set(x, y, big.At(2*x, 2*y))
		}
	}
	if d := HashDistance(m.DHash, DHash(small)); d > 6 {
		t.Errorf("large vs half-size dHash distance %d", d)
	}
}
