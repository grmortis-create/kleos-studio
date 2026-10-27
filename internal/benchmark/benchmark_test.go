package benchmark

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"

	"kleos/internal/analysis"
	"kleos/internal/model"
	"kleos/internal/scoring"
	"kleos/internal/store"
	"kleos/internal/youtube"
)

func thumb(textH float64, lines int, face float64) *model.ThumbMetrics {
	m := &model.ThumbMetrics{Width: 1280, Height: 720, Brightness: 0.5, Contrast: 0.25, Colorfulness: 50, Saturation: 0.5,
		Sharpness: 0.6, Clutter: 0.4, MobileContrast: 0.6, SubjectFocus: 0.5}
	if textH > 0 {
		m.TextHeight, m.TextLines = textH, lines
		m.TextBoxes = []model.Box{{X: 0.1, Y: 0.1, W: 0.5, H: textH * 1.16}}
		m.TextCoverage = 0.5 * textH * 1.16
	}
	if face > 0 {
		m.FaceCount = 1
		m.FaceArea = face
		s := math.Sqrt(face)
		m.Faces = []model.Box{{X: 0.5, Y: 0.2, W: s, H: s}}
	}
	return m
}

func TestAggregate(t *testing.T) {
	chans := []channelResult{
		{info: scoring.BenchChannel{Input: "@a"}, thumbs: []*model.ThumbMetrics{thumb(0.2, 1, 0.1), thumb(0.1, 2, 0), thumb(0, 0, 0.05), thumb(0.3, 1, 0.2)}},
		{info: scoring.BenchChannel{Input: "@b", Error: "resolve: not found"}},
	}
	g := aggregate("Test", chans)
	if g.Thumbs != 4 || len(g.Channels) != 2 {
		t.Fatalf("thumbs %d channels %d", g.Thumbs, len(g.Channels))
	}
	if g.Shares[scoring.ShareWithText] != 0.75 || g.Shares[scoring.ShareWithFace] != 0.75 {
		t.Errorf("shares %+v", g.Shares)
	}
	th := g.Metrics["textHeight"]
	if th.N != 3 || th.P50 != 0.2 || th.Q[0] != 0.1 || th.Q[20] != 0.3 {
		t.Errorf("textHeight dist %+v", th)
	}
	if g.Metrics["faceArea"].N != 3 || g.Metrics["contrast"].N != 4 {
		t.Errorf("populations: face %d contrast %d", g.Metrics["faceArea"].N, g.Metrics["contrast"].N)
	}
	if c := g.Channels[0]; c.Thumbs != 4 || c.TextShare != 0.75 || c.TextHeight != 0.2 || c.FaceArea != 0.1 {
		t.Errorf("channel stats %+v", c)
	}
	if g.Channels[1].Error == "" || g.Channels[1].Thumbs != 0 {
		t.Errorf("failed channel %+v", g.Channels[1])
	}
	b := &scoring.Benchmark{Version: 1, Groups: map[string]*scoring.BenchGroup{"x": g}}
	if err := b.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestCleanGroups(t *testing.T) {
	tests := []struct {
		name    string
		in      []Group
		wantErr bool
		want    int
	}{
		{"defaults", nil, false, len(DefaultGroups()[0].Channels) + len(DefaultGroups()[1].Channels)},
		{"dedupe", []Group{{ID: "g", Channels: []string{" @A ", "@a", "", "@b"}}}, false, 2},
		{"no id", []Group{{Channels: []string{"@a"}}}, true, 0},
		{"empty", []Group{{ID: "g", Channels: []string{" "}}}, true, 0},
		{"too many", []Group{{ID: "g", Channels: func() []string {
			var s []string
			for i := 0; i <= MaxChannels; i++ {
				s = append(s, fmt.Sprintf("@c%d", i))
			}
			return s
		}()}}, true, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gs, err := cleanGroups(tc.in)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err %v", err)
			}
			n := 0
			for _, g := range gs {
				n += len(g.Channels)
				if g.Label == "" {
					t.Errorf("group %s without label", g.ID)
				}
			}
			if n != tc.want {
				t.Errorf("channels %d, want %d", n, tc.want)
			}
		})
	}
}

func TestMergeAndStore(t *testing.T) {
	g1 := aggregate("A", []channelResult{{thumbs: []*model.ThumbMetrics{thumb(0.2, 1, 0.1)}}})
	g2 := aggregate("B", []channelResult{{thumbs: []*model.ThumbMetrics{thumb(0.05, 3, 0)}}})
	base := &scoring.Benchmark{Version: 1, Groups: map[string]*scoring.BenchGroup{scoring.BenchGlobal: g1, scoring.BenchGreek: g1}}
	upd := &scoring.Benchmark{Version: 1, BuiltAt: time.Now().UTC(), PerChannel: 9, Groups: map[string]*scoring.BenchGroup{scoring.BenchGreek: g2}}
	m := Merge(base, upd)
	if m.Groups[scoring.BenchGlobal] != g1 || m.Groups[scoring.BenchGreek] != g2 || m.PerChannel != 9 {
		t.Fatalf("merge %+v", m.Groups)
	}

	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	t.Cleanup(func() { _ = scoring.SetBenchmark(nil) })
	if ok, err := LoadStored(st); ok || err != nil {
		t.Fatalf("empty store: %v %v", ok, err)
	}
	if err := Save(st, m); err != nil {
		t.Fatal(err)
	}
	_ = scoring.SetBenchmark(nil)
	ok, err := LoadStored(st)
	if !ok || err != nil {
		t.Fatalf("load: %v %v", ok, err)
	}
	if d, ok := scoring.CurrentBenchmark().Dist(scoring.BenchGreek, "textLines"); !ok || d.P50 != 3 {
		t.Errorf("stored benchmark not applied: %+v", d)
	}
	if err := Save(st, &scoring.Benchmark{}); err == nil {
		t.Error("an empty benchmark must be rejected")
	}
}

// TestBuildLive builds a benchmark from real channels (network). It runs
// only when KLEOS_BENCH_OUT names the output JSON file (the embedded
// default is internal/scoring/benchmark_default.json). Optional:
// KLEOS_BENCH_GROUPS (JSON []Group, default DefaultGroups), KLEOS_BENCH_PER
// (videos per channel), KLEOS_BENCH_DEBUG (directory for annotated contact
// sheets: text boxes cyan, tallest line red, faces green).
func TestBuildLive(t *testing.T) {
	out := os.Getenv("KLEOS_BENCH_OUT")
	if out == "" {
		t.Skip("set KLEOS_BENCH_OUT to build a benchmark from real channels")
	}
	groups := DefaultGroups()
	if s := os.Getenv("KLEOS_BENCH_GROUPS"); s != "" {
		if err := json.Unmarshal([]byte(s), &groups); err != nil {
			t.Fatal(err)
		}
	}
	per := 0
	fmt.Sscan(os.Getenv("KLEOS_BENCH_PER"), &per)
	cache := os.Getenv("KLEOS_CACHE_DIR")
	if cache == "" {
		cache = t.TempDir()
	}
	hc := &http.Client{Timeout: 60 * time.Second}
	b := &Builder{
		YT:     youtube.New(youtube.Config{Mode: "keyless", Region: "GR", Lang: "en", HTTP: hc}),
		Thumbs: analysis.NewThumbAnalyzer(hc, cache),
	}
	debug := os.Getenv("KLEOS_BENCH_DEBUG")
	type shot struct {
		group, channel, id string
		m                  *model.ThumbMetrics
	}
	var (
		mu    sync.Mutex
		shots []shot
	)
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Minute)
	defer cancel()
	bench, err := b.Build(ctx, groups, Options{PerChannel: per,
		Progress: func(p float64, msg string) { t.Logf("%3.0f%% %s", p*100, msg) },
		OnThumb: func(g, c string, v *model.Video, m *model.ThumbMetrics) {
			mu.Lock()
			shots = append(shots, shot{g, c, v.ID, m})
			mu.Unlock()
		}})
	if err != nil {
		t.Fatal(err)
	}
	bench.Note = "Built by internal/benchmark TestBuildLive from the newest long-form uploads of the listed channels."
	data, err := json.MarshalIndent(bench, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(out, append(data, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	for id, g := range bench.Groups {
		t.Logf("== %s (%d thumbs) shares %+v", id, g.Thumbs, g.Shares)
		for _, c := range g.Channels {
			t.Logf("   %-28s %-26s subs %9d thumbs %2d text %.2f h %.3f face %.2f area %.3f %s", c.Input, c.Title, c.Subscribers, c.Thumbs, c.TextShare, c.TextHeight, c.FaceShare, c.FaceArea, c.Error)
		}
		keys := make([]string, 0, len(g.Metrics))
		for k := range g.Metrics {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			d := g.Metrics[k]
			t.Logf("   %-15s n %3d p10 %.3f p25 %.3f p50 %.3f p75 %.3f p90 %.3f", k, d.N, d.P10, d.P25, d.P50, d.P75, d.P90)
		}
	}
	// How the thumbnail rules judge the top creators' own thumbnails.
	stats := map[string]map[string]int{}
	var scores []float64
	for _, s := range shots {
		es := scoring.ScoreImage(s.m)
		scores = append(scores, es.Score)
		for _, c := range es.Checks {
			if stats[c.ID] == nil {
				stats[c.ID] = map[string]int{}
			}
			stats[c.ID][c.Status]++
		}
	}
	ids := make([]string, 0, len(stats))
	for id := range stats {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		st := stats[id]
		t.Logf("rule %-28s pass %3d warn %3d fail %3d info %3d", id, st[model.CheckPass], st[model.CheckWarn], st[model.CheckFail], st[model.CheckInfo])
	}
	sort.Float64s(scores)
	if n := len(scores); n > 0 {
		t.Logf("thumbnail score of top creators: p10 %.1f p50 %.1f p90 %.1f", scores[n/10], scores[n/2], scores[n*9/10])
	}
	if debug == "" {
		return
	}
	sort.Slice(shots, func(i, j int) bool {
		if shots[i].group != shots[j].group {
			return shots[i].group < shots[j].group
		}
		return shots[i].channel < shots[j].channel
	})
	var ims []*image.RGBA
	for _, s := range shots {
		data, err := b.Thumbs.CachedImage(ctx, s.id)
		if err != nil {
			continue
		}
		img, _, err := analysis.DecodeImage(data)
		if err != nil {
			continue
		}
		if r := analysis.DetectLetterbox(img); r != img.Bounds() {
			sub := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
			draw.Draw(sub, sub.Rect, img, r.Min, draw.Src)
			img = sub
		}
		ims = append(ims, annotate(img, s.m, fmt.Sprintf("%s %s h%.3f L%d f%.3f", trim(s.channel, 8), s.id[:5], scoring.TextHeightOf(s.m), scoring.TextRowsOf(s.m), s.m.FaceArea)))
	}
	writeSheets(t, debug, ims)
}

func trim(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

const sheetW, sheetH = 400, 225

// annotate scales the image to 400x225 and draws text boxes (cyan, the
// tallest red), faces (green) and a caption.
func annotate(img image.Image, m *model.ThumbMetrics, caption string) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, sheetW, sheetH))
	xdraw.ApproxBiLinear.Scale(out, out.Rect, img, img.Bounds(), xdraw.Src, nil)
	tall, th := -1, 0.0
	for i, bx := range m.TextBoxes {
		if bx.H > th {
			tall, th = i, bx.H
		}
	}
	for i, bx := range m.TextBoxes {
		c := color.RGBA{0, 255, 255, 255}
		if i == tall {
			c = color.RGBA{255, 0, 0, 255}
		}
		drawBox(out, bx, c)
	}
	for _, bx := range m.Faces {
		drawBox(out, bx, color.RGBA{0, 255, 0, 255})
	}
	draw.Draw(out, image.Rect(0, sheetH-16, sheetW, sheetH), image.NewUniform(color.RGBA{0, 0, 0, 200}), image.Point{}, draw.Over)
	d := font.Drawer{Dst: out, Src: image.NewUniform(color.RGBA{255, 255, 0, 255}), Face: basicfont.Face7x13, Dot: fixed.P(4, sheetH-4)}
	d.DrawString(strings.ToValidUTF8(caption, "?"))
	return out
}

func drawBox(img *image.RGBA, b model.Box, c color.RGBA) {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	x0, y0 := int(b.X*float64(w)), int(b.Y*float64(h))
	x1, y1 := min(w-1, int((b.X+b.W)*float64(w))-1), min(h-1, int((b.Y+b.H)*float64(h))-1)
	for x := x0; x <= x1; x++ {
		img.SetRGBA(x, y0, c)
		img.SetRGBA(x, y1, c)
	}
	for y := y0; y <= y1; y++ {
		img.SetRGBA(x0, y, c)
		img.SetRGBA(x1, y, c)
	}
}

// writeSheets writes contact sheets of 3x4 annotated thumbnails.
func writeSheets(t *testing.T, dir string, ims []*image.RGBA) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Logf("debug dir: %v", err)
		return
	}
	const cols, rows = 3, 4
	for s := 0; s*cols*rows < len(ims); s++ {
		sheet := image.NewRGBA(image.Rect(0, 0, cols*sheetW, rows*sheetH))
		for i := 0; i < cols*rows && s*cols*rows+i < len(ims); i++ {
			im := ims[s*cols*rows+i]
			r := image.Rect((i%cols)*sheetW, (i/cols)*sheetH, (i%cols)*sheetW+sheetW, (i/cols)*sheetH+sheetH)
			draw.Draw(sheet, r, im, im.Rect.Min, draw.Src)
		}
		fh, err := os.Create(filepath.Join(dir, fmt.Sprintf("sheet%02d.png", s+1)))
		if err != nil {
			t.Logf("debug create: %v", err)
			return
		}
		_ = png.Encode(fh, sheet)
		fh.Close()
	}
}
