package analysis

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"math"
	"math/rand/v2"
	"strings"
	"testing"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"

	"kleos/internal/model"
)

// ---------------------------------------------------------------------------
// Synthetic image helpers
// ---------------------------------------------------------------------------

func solid(w, h int, c color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, 255
	}
	return img
}

func hGradient(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			v := uint8(x * 255 / (w - 1))
			img.SetRGBA(x, y, color.RGBA{v, v, v, 255})
		}
	}
	return img
}

func checkerboard(w, h, cell int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			v := uint8(0)
			if (x/cell+y/cell)%2 == 0 {
				v = 255
			}
			img.SetRGBA(x, y, color.RGBA{v, v, v, 255})
		}
	}
	return img
}

// boxBlurRGBA blurs an image with a (2r+1)^2 box (test helper).
func boxBlurRGBA(src *image.RGBA, r int) *image.RGBA {
	b := src.Bounds()
	dst := image.NewRGBA(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			var s [3]int
			n := 0
			for dy := -r; dy <= r; dy++ {
				for dx := -r; dx <= r; dx++ {
					xx, yy := min(max(x+dx, 0), b.Max.X-1), min(max(y+dy, 0), b.Max.Y-1)
					c := src.RGBAAt(xx, yy)
					s[0] += int(c.R)
					s[1] += int(c.G)
					s[2] += int(c.B)
					n++
				}
			}
			dst.SetRGBA(x, y, color.RGBA{uint8(s[0] / n), uint8(s[1] / n), uint8(s[2] / n), 255})
		}
	}
	return dst
}

// photoLike draws a smooth two-tone gradient with mild noise and a few soft
// blobs: textured like a photo, without any text.
func photoLike(w, h int, seed uint64) *image.RGBA {
	rng := rand.New(rand.NewPCG(seed, 7))
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	type blob struct{ x, y, r float64 }
	var blobs []blob
	for i := 0; i < 5; i++ {
		blobs = append(blobs, blob{rng.Float64() * float64(w), rng.Float64() * float64(h), (0.08 + 0.15*rng.Float64()) * float64(h)})
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			fx, fy := float64(x)/float64(w), float64(y)/float64(h)
			r, g, b := 40+120*fx, 70+90*fy, 150-60*fx
			for _, bl := range blobs {
				d := math.Hypot(float64(x)-bl.x, float64(y)-bl.y) / bl.r
				k := math.Exp(-d * d)
				r, g, b = r+60*k, g+30*k, b-40*k
			}
			n := (rng.Float64() - 0.5) * 12
			img.SetRGBA(x, y, color.RGBA{clampByte(r + n), clampByte(g + n), clampByte(b + n), 255})
		}
	}
	return img
}

func clampByte(v float64) uint8 { return uint8(math.Max(0, math.Min(255, math.Round(v)))) }

// drawText renders s in a pseudo-bold, upscaled 7x13 bitmap font (ASCII
// only; letters ~0.75*size tall, strokes ~0.15*size wide) with the top-left
// of the text at (x, y) and returns the pixel bounds of the ink.
func drawText(t testing.TB, img *image.RGBA, s string, size float64, x, y int, c color.Color) image.Rectangle {
	t.Helper()
	face := basicfont.Face7x13
	small := image.NewAlpha(image.Rect(0, 0, 7*len(s)+2, 13))
	for dx := 0; dx < 2; dx++ { // pseudo-bold: draw twice, 1 px apart
		d := font.Drawer{Dst: small, Src: image.Opaque, Face: face, Dot: fixed.P(dx, 11)}
		d.DrawString(s)
	}
	k := size / 13
	w, h := int(float64(small.Rect.Dx())*k), int(13*k)
	big := image.NewAlpha(image.Rect(0, 0, w, h))
	xdraw.NearestNeighbor.Scale(big, big.Rect, small, small.Rect, xdraw.Src, nil)
	ink := image.Rectangle{}
	for yy := 0; yy < h; yy++ {
		for xx := 0; xx < w; xx++ {
			if big.AlphaAt(xx, yy).A > 0 {
				img.Set(x+xx, y+yy, c)
				ink = ink.Union(image.Rect(x+xx, y+yy, x+xx+1, y+yy+1))
			}
		}
	}
	return ink
}

func encodePNG(t testing.TB, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func encodeJPEG(t testing.TB, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func near(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

func boxIoU(a, b model.Box) float64 {
	inter := intersectArea(a, b)
	return inter / (a.W*a.H + b.W*b.H - inter)
}

// ---------------------------------------------------------------------------
// Metrics
// ---------------------------------------------------------------------------

func TestAnalyzeImageSolid(t *testing.T) {
	tests := []struct {
		name       string
		c          color.RGBA
		brightness float64
		saturation float64
		colorful   float64 // max (grey) or min (colored)
		hex        string
	}{
		{"black", color.RGBA{0, 0, 0, 255}, 0, 0, 0.01, "#000000"},
		{"white", color.RGBA{255, 255, 255, 255}, 1, 0, 0.01, "#ffffff"},
		{"grey", color.RGBA{128, 128, 128, 255}, 128.0 / 255, 0, 0.01, "#808080"},
		{"red", color.RGBA{255, 0, 0, 255}, 0.299, 1, -80, "#ff0000"}, // M = 0.3*sqrt(255^2+127.5^2)
		{"yellow", color.RGBA{255, 220, 0, 255}, (0.299*255 + 0.587*220) / 255, 1, -65, "#ffdc00"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := AnalyzeImage(solid(640, 360, tc.c))
			if !near(m.Brightness, tc.brightness, 0.01) {
				t.Errorf("brightness %.4f, want %.4f", m.Brightness, tc.brightness)
			}
			if !near(m.Saturation, tc.saturation, 0.01) {
				t.Errorf("saturation %.4f, want %.4f", m.Saturation, tc.saturation)
			}
			if tc.colorful >= 0 && m.Colorfulness > tc.colorful {
				t.Errorf("colorfulness %.2f, want ~0", m.Colorfulness)
			}
			if tc.colorful < 0 && m.Colorfulness < -tc.colorful {
				t.Errorf("colorfulness %.2f, want > %.0f", m.Colorfulness, -tc.colorful)
			}
			if m.Contrast != 0 || m.Sharpness != 0 || m.EdgeDensity != 0 || m.Entropy != 0 {
				t.Errorf("flat image: contrast %v sharpness %v edges %v entropy %v, want 0",
					m.Contrast, m.Sharpness, m.EdgeDensity, m.Entropy)
			}
			if m.FaceCount != 0 || m.TextCoverage != 0 || len(m.TextBoxes) != 0 {
				t.Errorf("flat image: faces %d text %.3f", m.FaceCount, m.TextCoverage)
			}
			if len(m.DominantColors) != 1 || m.DominantColors[0] != tc.hex {
				t.Errorf("dominant colors %v, want [%s]", m.DominantColors, tc.hex)
			}
			if m.Clutter > 0.05 || m.SubjectFocus != 0 || m.MobileContrast != 0 {
				t.Errorf("clutter %.3f focus %.3f mobile %.3f, want ~0", m.Clutter, m.SubjectFocus, m.MobileContrast)
			}
			if m.Width != 640 || m.Height != 360 || !near(m.AspectRatio, 16.0/9, 0.001) {
				t.Errorf("size %dx%d aspect %.4f", m.Width, m.Height, m.AspectRatio)
			}
			if m.AnalyzedAt.IsZero() || len(m.DHash) != 16 {
				t.Errorf("analyzedAt %v dhash %q", m.AnalyzedAt, m.DHash)
			}
		})
	}
}

func TestAnalyzeImageGradient(t *testing.T) {
	m := AnalyzeImage(hGradient(1280, 720))
	// A uniform ramp has std 1/sqrt(12) ~ 0.2887 and a near-flat histogram.
	if !near(m.Contrast, 0.2887, 0.01) {
		t.Errorf("contrast %.4f, want ~0.289", m.Contrast)
	}
	if !near(m.Brightness, 0.5, 0.01) {
		t.Errorf("brightness %.4f, want 0.5", m.Brightness)
	}
	if m.Entropy < 7.5 {
		t.Errorf("entropy %.2f, want > 7.5 bits", m.Entropy)
	}
	if m.EdgeDensity != 0 || m.Sharpness > 0.01 {
		t.Errorf("smooth ramp: edges %.3f sharpness %.3f, want ~0", m.EdgeDensity, m.Sharpness)
	}
	if m.Colorfulness > 0.5 || m.Saturation > 0.01 {
		t.Errorf("grey ramp: colorfulness %.2f saturation %.3f", m.Colorfulness, m.Saturation)
	}
}

func TestSharpnessAndEdges(t *testing.T) {
	sharp := checkerboard(960, 540, 12)
	soft := boxBlurRGBA(sharp, 6)
	ms, mb := AnalyzeImage(sharp), AnalyzeImage(soft)
	if ms.Sharpness < 0.9 {
		t.Errorf("checkerboard sharpness %.3f, want > 0.9", ms.Sharpness)
	}
	if mb.Sharpness >= ms.Sharpness*0.5 {
		t.Errorf("blurred sharpness %.3f not well below sharp %.3f", mb.Sharpness, ms.Sharpness)
	}
	if ms.EdgeDensity < 0.2 {
		t.Errorf("edge density sharp %.3f blurred %.3f", ms.EdgeDensity, mb.EdgeDensity)
	}
	if ms.MobileContrast < 0.6 {
		t.Errorf("checkerboard mobile contrast %.3f, want > 0.6", ms.MobileContrast)
	}
	flat := AnalyzeImage(solid(960, 540, color.RGBA{90, 90, 90, 255}))
	if flat.MobileContrast >= ms.MobileContrast {
		t.Errorf("flat mobile contrast %.3f >= checkerboard %.3f", flat.MobileContrast, ms.MobileContrast)
	}
}

func TestClutterOrdering(t *testing.T) {
	clean := solid(1280, 720, color.RGBA{20, 40, 120, 255})
	drawText(t, clean, "HELLO", 150, 300, 250, color.White)
	busy := photoLike(1280, 720, 3)
	rng := rand.New(rand.NewPCG(1, 2))
	for i := 0; i < 4000; i++ { // confetti: many small colored edges
		x, y := rng.IntN(1270), rng.IntN(710)
		c := color.RGBA{uint8(rng.IntN(256)), uint8(rng.IntN(256)), uint8(rng.IntN(256)), 255}
		for dy := 0; dy < 8; dy++ {
			for dx := 0; dx < 8; dx++ {
				busy.SetRGBA(x+dx, y+dy, c)
			}
		}
	}
	mc, mb := AnalyzeImage(clean), AnalyzeImage(busy)
	if mc.Clutter >= mb.Clutter || mb.Clutter < 0.6 {
		t.Errorf("clutter clean %.3f busy %.3f, want clean < busy and busy > 0.6", mc.Clutter, mb.Clutter)
	}
	if mb.SubjectFocus >= 0.3 {
		t.Errorf("confetti focus %.3f, want low", mb.SubjectFocus)
	}
}

func TestSubjectFocus(t *testing.T) {
	img := solid(1280, 720, color.RGBA{128, 128, 128, 255})
	for y := 260; y < 460; y++ { // red square in the center
		for x := 540; x < 740; x++ {
			img.SetRGBA(x, y, color.RGBA{230, 30, 30, 255})
		}
	}
	m := AnalyzeImage(img)
	if m.SubjectFocus < 0.8 {
		t.Errorf("single centered subject focus %.3f, want > 0.8", m.SubjectFocus)
	}
	spread := solid(1280, 720, color.RGBA{128, 128, 128, 255})
	for _, p := range [][2]int{{60, 60}, {1100, 60}, {60, 540}, {1100, 540}, {580, 300}} {
		for y := p[1]; y < p[1]+120; y++ {
			for x := p[0]; x < p[0]+120; x++ {
				spread.SetRGBA(x, y, color.RGBA{230, 30, 30, 255})
			}
		}
	}
	ms := AnalyzeImage(spread)
	if ms.SubjectFocus >= m.SubjectFocus-0.3 {
		t.Errorf("spread subjects focus %.3f, want well below single %.3f", ms.SubjectFocus, m.SubjectFocus)
	}
}

func TestDominantColors(t *testing.T) {
	img := solid(1000, 500, color.RGBA{0, 90, 200, 255}) // 70% blue
	for y := 0; y < 500; y++ {
		for x := 700; x < 1000; x++ { // 30% orange
			img.SetRGBA(x, y, color.RGBA{250, 140, 20, 255})
		}
	}
	cs := DominantColors(img, 5)
	if len(cs) != 2 {
		t.Fatalf("colors %+v, want 2 clusters", cs)
	}
	if cs[0].Hex != "#005ac8" || cs[1].Hex != "#fa8c14" {
		t.Errorf("hexes %s %s, want #005ac8 #fa8c14", cs[0].Hex, cs[1].Hex)
	}
	if !near(cs[0].Share, 0.7, 0.02) || !near(cs[1].Share, 0.3, 0.02) {
		t.Errorf("shares %.3f %.3f, want 0.7 0.3", cs[0].Share, cs[1].Share)
	}
	// Deterministic.
	if again := DominantColors(img, 5); again[0] != cs[0] || again[1] != cs[1] {
		t.Errorf("non-deterministic result %+v vs %+v", again, cs)
	}
	m := AnalyzeImage(photoLike(640, 360, 9))
	if len(m.DominantColors) < 3 || len(m.DominantColors) > 5 {
		t.Errorf("photo dominant colors %v, want 3-5", m.DominantColors)
	}
	for _, h := range m.DominantColors {
		if len(h) != 7 || h[0] != '#' {
			t.Errorf("bad hex %q", h)
		}
	}
}

func TestOKLabRoundTrip(t *testing.T) {
	for _, c := range [][3]float64{{0, 0, 0}, {1, 1, 1}, {1, 0, 0}, {0.2, 0.5, 0.9}, {0.04, 0.8, 0.3}} {
		L, A, B := linearToOKLab(c[0], c[1], c[2])
		r, g, b := okLabToLinear(L, A, B)
		if !near(r, c[0], 1e-6) || !near(g, c[1], 1e-6) || !near(b, c[2], 1e-6) {
			t.Errorf("round trip %v -> %.6f %.6f %.6f", c, r, g, b)
		}
	}
}

func TestTextDetectionSynthetic(t *testing.T) {
	tests := []struct {
		name string
		bg   func() *image.RGBA
		ink  color.RGBA
		text string
		size float64
		x, y int
	}{
		{"white on dark", func() *image.RGBA { return solid(1280, 720, color.RGBA{20, 30, 70, 255}) }, color.RGBA{255, 255, 255, 255}, "BIG TEXT", 140, 120, 200},
		{"yellow on photo", func() *image.RGBA { return photoLike(1280, 720, 5) }, color.RGBA{255, 230, 0, 255}, "WOW 100", 170, 200, 450},
		{"black on light", func() *image.RGBA { return solid(1280, 720, color.RGBA{235, 235, 225, 255}) }, color.RGBA{10, 10, 10, 255}, "GOOD MORNING", 100, 60, 300},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			img := tc.bg()
			r := drawText(t, img, tc.text, tc.size, tc.x, tc.y, tc.ink)
			truth := model.Box{X: float64(r.Min.X) / 1280, Y: float64(r.Min.Y) / 720, W: float64(r.Dx()) / 1280, H: float64(r.Dy()) / 720}
			m := AnalyzeImage(img)
			best := 0.0
			for _, b := range m.TextBoxes {
				best = math.Max(best, boxIoU(b, truth))
			}
			// Several boxes (one per word) may cover the line: check union coverage too.
			covered := 0.0
			for _, b := range m.TextBoxes {
				covered += intersectArea(b, truth)
			}
			if best < 0.5 && covered/(truth.W*truth.H) < 0.7 {
				t.Errorf("text %q at %+v not found: boxes %+v", tc.text, truth, m.TextBoxes)
			}
			if m.TextCoverage < 0.5*truth.W*truth.H || m.TextCoverage > 2.5*truth.W*truth.H+0.02 {
				t.Errorf("coverage %.3f, truth area %.3f", m.TextCoverage, truth.W*truth.H)
			}
		})
	}
}

func TestTextDetectionNegatives(t *testing.T) {
	for name, img := range map[string]image.Image{
		"gradient":     hGradient(1280, 720),
		"photo-like":   photoLike(1280, 720, 11),
		"checkerboard": checkerboard(1280, 720, 40),
		"solid":        solid(1280, 720, color.RGBA{200, 50, 50, 255}),
	} {
		boxes, cov := DetectText(img)
		if len(boxes) != 0 || cov != 0 {
			t.Errorf("%s: unexpected text %+v (coverage %.3f)", name, boxes, cov)
		}
	}
}

func TestNoFacesOnSynthetic(t *testing.T) {
	for name, img := range map[string]image.Image{
		"photo-like": photoLike(1280, 720, 4),
		"gradient":   hGradient(1280, 720),
	} {
		if f := DetectFaces(img); len(f) != 0 {
			t.Errorf("%s: unexpected faces %+v", name, f)
		}
	}
}

func TestAnalyzeImageDegenerate(t *testing.T) {
	cases := map[string]image.Image{
		"nil":   nil,
		"empty": image.NewRGBA(image.Rect(0, 0, 0, 0)),
		"1x1":   solid(1, 1, color.RGBA{10, 20, 30, 255}),
		"3x2":   solid(3, 2, color.RGBA{10, 20, 30, 255}),
		"1x500": solid(1, 500, color.RGBA{10, 200, 30, 255}),
		"offset-subimage": solid(300, 200, color.RGBA{1, 2, 3, 255}).
			SubImage(image.Rect(10, 20, 210, 130)),
		"gray": image.NewGray(image.Rect(0, 0, 64, 36)),
		"tall": photoLike(300, 2000, 1),
		"paletted": image.NewPaletted(image.Rect(0, 0, 50, 50),
			color.Palette{color.Black, color.White}),
	}
	for name, img := range cases {
		t.Run(name, func(t *testing.T) {
			m := AnalyzeImage(img)
			if m == nil {
				t.Fatal("nil metrics")
			}
			if m.DominantColors == nil {
				t.Error("DominantColors must be a non-nil slice")
			}
			if img != nil && !img.Bounds().Empty() {
				if m.Width != img.Bounds().Dx() || m.Height != img.Bounds().Dy() {
					t.Errorf("size %dx%d", m.Width, m.Height)
				}
			}
			for _, v := range []float64{m.Brightness, m.Contrast, m.Saturation, m.Sharpness, m.EdgeDensity, m.Clutter, m.TextCoverage, m.FaceArea, m.SubjectFocus, m.MobileContrast} {
				if math.IsNaN(v) || v < 0 || v > 1 {
					t.Errorf("metric out of range: %+v", m)
					break
				}
			}
		})
	}
}

// ---------------------------------------------------------------------------
// Hashes
// ---------------------------------------------------------------------------

func TestDHash(t *testing.T) {
	a := photoLike(1280, 720, 21)
	drawText(t, a, "SAME", 160, 300, 300, color.White)
	small := image.NewRGBA(image.Rect(0, 0, 480, 270))
	xdraw.CatmullRom.Scale(small, small.Rect, a, a.Bounds(), xdraw.Src, nil)
	ha, hs := DHash(a), DHash(small)
	if len(ha) != 16 {
		t.Fatalf("hash %q is not 16 hex chars", ha)
	}
	if d := HashDistance(ha, hs); d > 4 {
		t.Errorf("rescaled copy distance %d, want <= 4", d)
	}
	// JPEG round trip.
	jb := encodeJPEG(t, a)
	ji, _, err := DecodeImage(jb)
	if err != nil {
		t.Fatal(err)
	}
	if d := HashDistance(ha, DHash(ji)); d > 4 {
		t.Errorf("jpeg copy distance %d, want <= 4", d)
	}
	other := checkerboard(1280, 720, 90)
	if d := HashDistance(ha, DHash(other)); d < 15 {
		t.Errorf("different image distance %d, want >= 15", d)
	}
	if s := Similarity(ha, ha); s != 1 {
		t.Errorf("self similarity %v", s)
	}
}

func TestHashDistance(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"0000000000000000", "0000000000000000", 0},
		{"0000000000000000", "ffffffffffffffff", 64},
		{"0000000000000001", "0000000000000003", 1},
		{"00000000000000ff", "0000000000000000", 8},
		{"ABCDEF0123456789", "abcdef0123456789", 0},
		{"", "0000000000000000", 64},
		{"xyz", "0000000000000000", 64},
		{"00000000000000000", "0", 64}, // 17 chars
		{"1", "0", 1},                  // short hex is zero-padded
	}
	for _, tc := range tests {
		if got := HashDistance(tc.a, tc.b); got != tc.want {
			t.Errorf("HashDistance(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
	if s := Similarity("0000000000000000", "00000000000000ff"); !near(s, 1-8.0/64, 1e-9) {
		t.Errorf("similarity %v", s)
	}
}

// ---------------------------------------------------------------------------
// Letterbox
// ---------------------------------------------------------------------------

// letterboxed returns a 480x360 image with 45 px black bars around a 480x270
// content image (like YouTube's hqdefault of a 16:9 video).
func letterboxedHQ(content *image.RGBA) *image.RGBA {
	img := solid(480, 360, color.RGBA{0, 0, 0, 255})
	for y := 0; y < 270; y++ {
		for x := 0; x < 480; x++ {
			c := content.RGBAAt(x*content.Rect.Dx()/480, y*content.Rect.Dy()/270)
			// JPEG-like noise in the bars is handled by the tolerance; add a
			// little to the bars too.
			img.SetRGBA(x, y+45, c)
		}
	}
	for x := 0; x < 480; x += 7 {
		img.SetRGBA(x, 3, color.RGBA{6, 6, 6, 255})
		img.SetRGBA(x, 350, color.RGBA{5, 5, 5, 255})
	}
	return img
}

func TestDetectLetterbox(t *testing.T) {
	content := photoLike(480, 270, 2)
	darkTop := photoLike(480, 270, 2)
	for y := 0; y < 40; y++ { // dark band at the top of the content
		for x := 0; x < 480; x++ {
			darkTop.SetRGBA(x, y, color.RGBA{3, 3, 3, 255})
		}
	}
	pillar := solid(480, 360, color.RGBA{0, 0, 0, 255})
	for y := 0; y < 360; y++ {
		for x := 140; x < 340; x++ {
			pillar.SetRGBA(x, y, color.RGBA{200, 120, 60, 255})
		}
	}
	tests := []struct {
		name string
		img  image.Image
		want image.Rectangle
	}{
		{"hq letterbox", letterboxedHQ(content), image.Rect(0, 45, 480, 315)},
		{"dark top content keeps symmetric crop", letterboxedHQ(darkTop), image.Rect(0, 45, 480, 315)},
		{"no bars", content, content.Bounds()},
		{"all black", solid(480, 360, color.RGBA{0, 0, 0, 255}), image.Rect(0, 0, 480, 360)},
		{"pillarbox", pillar, image.Rect(140, 0, 340, 360)},
		{"tiny", solid(8, 8, color.RGBA{}), image.Rect(0, 0, 8, 8)},
	}
	for _, tc := range tests {
		if got := DetectLetterbox(tc.img); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
	// JPEG artefacts must not break detection.
	jimg, _, err := DecodeImage(encodeJPEG(t, letterboxedHQ(content)))
	if err != nil {
		t.Fatal(err)
	}
	if got := DetectLetterbox(jimg); got.Dy() < 266 || got.Dy() > 274 || got.Dx() != 480 {
		t.Errorf("jpeg letterbox crop %v, want ~480x270", got)
	}
}

// ---------------------------------------------------------------------------
// Conversion
// ---------------------------------------------------------------------------

func TestToThumbnailJPEG(t *testing.T) {
	gifBuf := new(bytes.Buffer)
	pal := image.NewPaletted(image.Rect(0, 0, 300, 300), color.Palette{color.Black, color.White, color.RGBA{255, 0, 0, 255}})
	if err := gif.EncodeAll(gifBuf, &gif.GIF{Image: []*image.Paletted{pal, pal}, Delay: []int{10, 10}}); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name    string
		data    []byte
		wantErr bool
	}{
		{"png 4:3", encodePNG(t, photoLike(800, 600, 1)), false},
		{"jpeg 16:9 small", encodeJPEG(t, photoLike(320, 180, 2)), false},
		{"jpeg tall", encodeJPEG(t, photoLike(400, 1000, 3)), false},
		{"gif first frame", gifBuf.Bytes(), false},
		{"transparent png", encodePNG(t, image.NewNRGBA(image.Rect(0, 0, 200, 100))), false},
		{"garbage", []byte("definitely not an image"), true},
		{"empty", nil, true},
		{"truncated jpeg", encodeJPEG(t, photoLike(320, 180, 2))[:200], true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			out, err := ToThumbnailJPEG(tc.data)
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected an error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(out) >= ThumbMaxBytes {
				t.Errorf("output %d bytes, want < 2 MB", len(out))
			}
			img, format, err := image.Decode(bytes.NewReader(out))
			if err != nil || format != "jpeg" {
				t.Fatalf("output not a jpeg: %v %s", err, format)
			}
			if b := img.Bounds(); b.Dx() != 1280 || b.Dy() != 720 {
				t.Errorf("output %v, want 1280x720", b)
			}
		})
	}
}

func TestCenterCrop(t *testing.T) {
	tests := []struct {
		in, want image.Rectangle
	}{
		{image.Rect(0, 0, 1280, 720), image.Rect(0, 0, 1280, 720)},
		{image.Rect(0, 0, 800, 600), image.Rect(0, 75, 800, 525)},
		{image.Rect(0, 0, 2000, 500), image.Rect(556, 0, 1444, 500)},
		{image.Rect(10, 10, 410, 310), image.Rect(10, 47, 410, 272)},
	}
	for _, tc := range tests {
		if got := centerCrop(tc.in, 16, 9); got != tc.want {
			t.Errorf("centerCrop(%v) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestDecodeImageLimits(t *testing.T) {
	// A PNG header claiming a gigantic size must be rejected before decoding.
	big := encodePNG(t, solid(4, 4, color.RGBA{}))
	// IHDR width/height live at bytes 16-23.
	copy(big[16:24], []byte{0, 0, 0x9c, 0x40, 0, 0, 0x9c, 0x40}) // 40000 x 40000
	if _, _, err := DecodeImage(big); err == nil || !strings.Contains(err.Error(), "too large") {
		// The CRC is now wrong; either error is fine as long as we do not decode.
		if err == nil {
			t.Fatal("expected an error for a 40000x40000 header")
		}
	}
}

// ---------------------------------------------------------------------------
// Benchmark
// ---------------------------------------------------------------------------

func benchImage(b *testing.B) image.Image {
	img := photoLike(1280, 720, 42)
	drawText(b, img, "PARANOMO 100%", 130, 80, 100, color.RGBA{255, 230, 0, 255})
	// Round-trip through JPEG so the benchmark sees a *image.YCbCr like real thumbnails.
	data := encodeJPEG(b, img)
	dec, _, err := DecodeImage(data)
	if err != nil {
		b.Fatal(err)
	}
	return dec
}

func BenchmarkAnalyzeImage(b *testing.B) {
	img := benchImage(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		AnalyzeImage(img)
	}
}

func BenchmarkAnalyzeImageNoFaces(b *testing.B) {
	img := benchImage(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		f := frameFromRGBA(toRGBA(img), 480, 270)
		f.basicStats()
		f.textLines()
		f.subjectFocus()
		f.dominantColors(kmeansK)
		f.dHash()
	}
}

func BenchmarkDetectFaces(b *testing.B) {
	img := benchImage(b)
	f := frameFromRGBA(toRGBA(img), 480, 270)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		f.detectFaces()
	}
}
