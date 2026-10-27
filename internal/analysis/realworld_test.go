package analysis

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"kleos/internal/model"
)

// realVideos mixes styles: Google for Developers (designed thumbnails with
// text and faces, Shorts composites), Greek creators (GL Show, Manos, 2J:
// bold text + faces; Hellenic Parliament TV: broadcast frames, several of
// them YouTube's auto frames; Mega Machines: plain machine photos), MrBeast,
// MKBHD, Veritasium, a kids cartoon channel and a dashcam channel (big
// yellow text). Expectations were checked by eye on 2026-10-27; creators
// can change thumbnails, so mismatches are counted, and the test fails only
// when more than a quarter of them disagree.
type realVideo struct {
	id, note string
	faces    int   // min faces expected (-1 = not checked)
	text     int   // 1 = big text expected, 0 = not checked
	custom   *bool // expected CustomLikely (nil = not checked)
}

var (
	yes, no = ptr(true), ptr(false)
)

var realVideos = []realVideo{
	{"CsF5oqVV5YE", "Google Dev", 1, 0, yes},
	{"SOF3_evPje8", "Google Dev", 1, 1, yes},
	{"LJ2v4-FvPcA", "Google Dev", -1, 0, yes},
	{"-nmcYcO-EE8", "Google Dev", -1, 0, yes},
	{"CaRRselKV6o", "GL Show (GR)", 1, 0, yes},
	{"YHckqReLO98", "GL Show (GR)", 1, 0, nil},
	{"CQHnmbTEGM0", "Manos (GR)", 1, 0, yes},
	{"4iMsU3WLI4Y", "Manos (GR)", 1, 0, yes},
	{"26TfaalE3RE", "2J (GR)", 1, 1, yes},
	{"u-R-a3_ELgI", "2J (GR)", 1, 1, yes},
	{"FoK_vebqojo", "Mega Machines (GR)", -1, 0, nil},
	{"bKnzpuRMO6c", "Mega Machines (GR)", -1, 0, nil},
	{"-7PbozugkMg", "Mega Machines (GR)", -1, 0, nil},
	{"3y-8sTg_jqs", "Parliament (GR)", 1, 0, no},
	{"-IWGG2tF7NU", "Parliament (GR)", 1, 0, no},
	{"eJx198vE9oI", "Parliament (GR)", -1, 0, no},
	{"AA4_2yPDmzI", "Parliament (GR)", -1, 0, no},
	{"6g7-Qb_5jVM", "Parliament (GR)", -1, 0, nil},
	{"UzPhMA9Eju0", "Zouzounia (GR)", -1, 1, yes},
	{"7pzfL297SMw", "Zouzounia (GR)", -1, 1, yes},
	{"mND4T0lzg_g", "MrBeast", 1, 0, yes},
	{"RE3_PGwDwhw", "MrBeast", 2, 1, yes},
	{"_4ELeWAgMwo", "MKBHD", -1, 0, yes},
	{"ESABTN4VtrA", "MKBHD", -1, 0, yes},
	{"Kap7mRzr13w", "Veritasium", -1, 0, yes},
	{"eyZEqSPeMwg", "Veritasium", -1, 0, yes},
	{"iqbYDzHgKuw", "Dashcam", -1, 1, yes},
	{"yXxryOH6sck", "Dashcam", -1, 1, yes},
}

func needNetwork(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("network test skipped in -short mode")
	}
	conn, err := net.DialTimeout("tcp", "i.ytimg.com:443", 3*time.Second)
	if err != nil {
		t.Skipf("no network: %v", err)
	}
	conn.Close()
}

// TestRealThumbnails analyzes real YouTube thumbnails and prints a metrics
// table. Set KLEOS_DEBUG_DIR to also write annotated PNGs (faces green, text
// red) for visual inspection.
func TestRealThumbnails(t *testing.T) {
	needNetwork(t)
	cacheDir := os.Getenv("KLEOS_CACHE_DIR")
	if cacheDir == "" {
		cacheDir = t.TempDir()
	}
	a := NewThumbAnalyzer(&http.Client{}, cacheDir)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	debugDir := os.Getenv("KLEOS_DEBUG_DIR")
	var sheet []*image.RGBA
	var b strings.Builder
	fmt.Fprintf(&b, "\n%-12s %-18s %-6s %-5s %4s %4s %5s %4s %4s %4s %4s %4s %4s %4s %4s %4s %4s %4s %3s %-4s %s\n",
		"id", "channel", "var", "cust", "fdis", "bri", "colr", "sat", "con", "shrp", "edge", "ent", "clut", "txt", "nTx", "face", "fAr", "foc", "mob", "ms", "colors")
	ok, checks, mismatches := 0, 0, 0
	for _, v := range realVideos {
		rep, err := a.InspectVideo(ctx, v.id, "")
		if err != nil {
			t.Logf("%s: %v", v.id, err)
			continue
		}
		ok++
		m := rep.Image.Metrics
		if m.Width == 0 || m.Height == 0 || m.DHash == "" || len(m.DominantColors) == 0 {
			t.Errorf("%s: incomplete metrics %+v", v.id, m)
		}
		if ar := m.AspectRatio; ar < 1.7 || ar > 1.85 {
			t.Errorf("%s: aspect %.3f after letterbox crop, want ~1.78", v.id, ar)
		}
		fmt.Fprintf(&b, "%-12s %-18s %-6s %-5v %4d %4.2f %5.1f %4.2f %4.2f %4.2f %4.2f %4.1f %4.2f %4.2f %4d %4d %4.2f %4.2f %4.2f %4d %s\n",
			v.id, v.note, m.Variant, m.CustomLikely, rep.FrameDistance, m.Brightness, m.Colorfulness, m.Saturation, m.Contrast,
			m.Sharpness, m.EdgeDensity, m.Entropy, m.Clutter, m.TextCoverage, len(m.TextBoxes), m.FaceCount, m.FaceArea,
			m.SubjectFocus, m.MobileContrast, rep.Image.Raw.DurationMicro/1000, strings.Join(m.DominantColors, " "))
		checks++
		var miss []string
		if v.faces >= 0 && m.FaceCount < v.faces {
			miss = append(miss, fmt.Sprintf("faces %d < %d", m.FaceCount, v.faces))
		}
		if v.text == 1 && m.TextCoverage < 0.02 {
			miss = append(miss, fmt.Sprintf("text coverage %.3f", m.TextCoverage))
		}
		if v.custom != nil && m.CustomLikely != *v.custom {
			miss = append(miss, fmt.Sprintf("customLikely %v (frame distance %d)", m.CustomLikely, rep.FrameDistance))
		}
		if len(miss) > 0 {
			mismatches++
			fmt.Fprintf(&b, "    MISMATCH %s\n", strings.Join(miss, ", "))
		}
		for _, tb := range m.TextBoxes {
			fmt.Fprintf(&b, "    text %+v\n", tb)
		}
		for _, fd := range rep.Image.Faces {
			fmt.Fprintf(&b, "    face %+v score %.1f\n", fd.Box, fd.Score)
		}
		if debugDir != "" {
			if data, err := a.CachedImage(ctx, v.id); err == nil {
				if im := annotate(data, rep); im != nil {
					sheet = append(sheet, im)
				}
			}
		}
	}
	t.Log(b.String())
	if debugDir != "" {
		writeSheets(t, debugDir, sheet)
	}
	if ok == 0 {
		t.Skip("no thumbnail could be fetched")
	}
	t.Logf("%d thumbnails, %d with mismatching expectations", checks, mismatches)
	if mismatches*4 > checks {
		t.Errorf("%d of %d thumbnails disagree with the expectations", mismatches, checks)
	}
}

// annotate draws faces (green) and text lines (red) on the 480 px work frame.
func annotate(data []byte, rep *VideoThumbReport) *image.RGBA {
	img, _, err := DecodeImage(data)
	if err != nil {
		return nil
	}
	if rep.Letterboxed {
		img = cropImage(img, DetectLetterbox(img))
	}
	b := img.Bounds()
	w, h := workSize(b.Dx(), b.Dy())
	f := frameFromRGBA(toRGBA(img), w, h)
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < w*h; i++ {
		out.Pix[4*i] = uint8(f.r[i]*255 + 0.5)
		out.Pix[4*i+1] = uint8(f.g[i]*255 + 0.5)
		out.Pix[4*i+2] = uint8(f.b[i]*255 + 0.5)
		out.Pix[4*i+3] = 255
	}
	m := rep.Image.Metrics
	for _, bx := range m.Faces {
		drawBox(out, bx, color.RGBA{0, 255, 0, 255})
	}
	for _, bx := range m.TextBoxes {
		drawBox(out, bx, color.RGBA{0, 255, 255, 255})
	}
	return out
}

// writeSheets writes contact sheets of 2x4 annotated thumbnails.
func writeSheets(t *testing.T, dir string, ims []*image.RGBA) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Logf("debug dir: %v", err)
		return
	}
	const cw, chh = 480, 270
	for s := 0; s*8 < len(ims); s++ {
		sheet := image.NewRGBA(image.Rect(0, 0, 2*cw, 4*chh))
		for i := 0; i < 8 && s*8+i < len(ims); i++ {
			im := ims[s*8+i]
			r := image.Rect((i%2)*cw, (i/2)*chh, (i%2)*cw+cw, (i/2)*chh+chh)
			draw.Draw(sheet, r, im, im.Rect.Min, draw.Src)
		}
		fh, err := os.Create(filepath.Join(dir, fmt.Sprintf("sheet%d_%d.png", s+1, time.Now().Unix()%100000)))
		if err != nil {
			t.Logf("debug create: %v", err)
			return
		}
		_ = png.Encode(fh, sheet)
		fh.Close()
	}
}

func drawBox(img *image.RGBA, b model.Box, c color.RGBA) {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	x0, y0 := int(b.X*float64(w)), int(b.Y*float64(h))
	x1, y1 := int((b.X+b.W)*float64(w))-1, int((b.Y+b.H)*float64(h))-1
	for t := 0; t < 2; t++ {
		for x := x0; x <= x1; x++ {
			img.SetRGBA(x, y0+t, c)
			img.SetRGBA(x, y1-t, c)
		}
		for y := y0; y <= y1; y++ {
			img.SetRGBA(x0+t, y, c)
			img.SetRGBA(x1-t, y, c)
		}
	}
}

// TestRealLinks checks real URLs (network). Social sites change their bot
// handling often, so only stable expectations fail the test; the rest is
// logged for the report.
func TestRealLinks(t *testing.T) {
	needNetwork(t)
	l := NewLinkChecker(nil)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	tests := []struct {
		url    string
		wantOK *bool // nil = only log
	}{
		{"https://www.google.com", ptr(true)},
		{"https://this-domain-does-not-exist-kleos-9x7.gr", ptr(false)},
		{"https://www.youtube.com/@thisuserdoesnotexist_kleos_9x7", ptr(false)},
		{"https://www.youtube.com/watch?v=aaaaaaaaaaa", ptr(false)},
		{"https://youtu.be/CsF5oqVV5YE", ptr(true)},
		{"https://www.youtube.com/channel/UC_x5XG1OV2P6uZZ5FSM9Ttw", ptr(true)},
		{"https://www.youtube.com/channel/UCxxxxxxxxxxxxxxxxxxxxxx", ptr(false)},
		{"https://www.instagram.com/instagram/", ptr(true)},
		{"https://www.instagram.com/thisuserdoesnotexist_kleos_9x7/", nil},
		{"https://www.tiktok.com/@tiktok", ptr(true)},
		{"https://www.tiktok.com/@thisuserdoesnotexist_kleos_9x7", nil},
		{"https://www.facebook.com/facebook", ptr(true)},
		{"https://x.com/YouTube", ptr(true)},
		{"https://x.com/thisuserdoesnotexist_k9", nil},
		{"https://www.linkedin.com/company/google", ptr(true)},
		{"mailto:info@example.gr", ptr(true)},
	}
	var urls []string
	for _, tc := range tests {
		urls = append(urls, tc.url)
	}
	res := l.Check(ctx, urls)
	var b strings.Builder
	for _, tc := range tests {
		h := res[tc.url]
		fmt.Fprintf(&b, "\n%-62s ok=%-5v status=%-3d redirects=%d %4dms %s", tc.url, h.OK, h.Status, h.Redirects, h.ResponseMs, h.Error)
		if tc.wantOK != nil && h.OK != *tc.wantOK {
			t.Errorf("%s: ok=%v (status %d, %q), want %v", tc.url, h.OK, h.Status, h.Error, *tc.wantOK)
		}
	}
	t.Log(b.String())
}

func ptr[T any](v T) *T { return &v }
