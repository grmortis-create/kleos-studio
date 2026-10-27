package analysis

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// TestTextDiag prints every detected text line of the images in
// KLEOS_DIAG_DIR (*.jpg) with its statistics (tuning aid; skipped otherwise).
func TestTextDiag(t *testing.T) {
	dir := os.Getenv("KLEOS_DIAG_DIR")
	if dir == "" {
		t.Skip("set KLEOS_DIAG_DIR")
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.jpg"))
	sort.Strings(files)
	only := os.Getenv("KLEOS_DIAG_ONLY")
	var b strings.Builder
	for _, fn := range files {
		if only != "" && !strings.Contains(only, filepath.Base(fn)[:11]) {
			continue
		}
		data, err := os.ReadFile(fn)
		if err != nil {
			continue
		}
		img, _, err := DecodeImage(data)
		if err != nil {
			continue
		}
		img = cropImage(img, DetectLetterbox(img))
		f := workFrame(img)
		var faces []FaceDetection = f.detectFaces()
		lines := f.textLines()
		fmt.Fprintf(&b, "%s faces %d lines %d\n", filepath.Base(fn)[:11], len(faces), len(lines))
		for _, l := range lines {
			fmt.Fprintf(&b, "   y %.3f x %.3f h %.3f w %.3f gl %2d comps %2d gH %.3f multi %.2f fill %.2f con %.2f ink %.2f,%.2f,%.2f skin %.2f keep %v\n",
				float64(l.y0)/float64(f.h), float64(l.x0)/float64(f.w), float64(l.y1-l.y0)/float64(f.h), float64(l.x1-l.x0)/float64(f.w),
				l.glyphs, l.comps, float64(l.glyphH)/float64(f.h), l.multiRun, l.fill, l.contrast, l.r, l.g, l.b, f.skinShare(l), f.plausibleLine(l))
		}
	}
	t.Log("\n" + b.String())
}
