package analysis

import (
	"image"
	"image/color"
	"math"
	"testing"
)

func TestTextLayoutSynthetic(t *testing.T) {
	type line struct {
		s    string
		size float64
		x, y int
	}
	tests := []struct {
		name  string
		lines []line
		rows  int
	}{
		{"one big headline", []line{{"BIG TEXT", 140, 120, 200}}, 1},
		{"two stacked lines", []line{{"BIG TEXT", 120, 100, 80}, {"GOOD DAY", 120, 100, 330}}, 2},
		{"small caption", []line{{"SMALL CAPTION HERE", 54, 80, 560}}, 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			img := solid(1280, 720, color.RGBA{20, 30, 70, 255})
			tallest := 0
			var ink image.Rectangle
			for _, l := range tc.lines {
				r := drawText(t, img, l.s, l.size, l.x, l.y, color.RGBA{255, 255, 255, 255})
				tallest = max(tallest, r.Dy())
				ink = ink.Union(r)
			}
			m := AnalyzeImage(img)
			truth := float64(tallest) / 720
			if m.TextHeight < 0.8*truth || m.TextHeight > 1.2*truth {
				t.Errorf("TextHeight %.3f, ink height %.3f (boxes %+v)", m.TextHeight, truth, m.TextBoxes)
			}
			if m.TextLines != tc.rows {
				t.Errorf("TextLines %d, want %d (boxes %+v)", m.TextLines, tc.rows, m.TextBoxes)
			}
			cx := float64(ink.Min.X+ink.Max.X) / 2 / 1280
			cy := float64(ink.Min.Y+ink.Max.Y) / 2 / 720
			if math.Abs(m.TextCenterX-cx) > 0.08 || math.Abs(m.TextCenterY-cy) > 0.08 {
				t.Errorf("text centre %.2f,%.2f, ink centre %.2f,%.2f", m.TextCenterX, m.TextCenterY, cx, cy)
			}
		})
	}
	m := AnalyzeImage(solid(1280, 720, color.RGBA{200, 50, 50, 255}))
	if m.TextHeight != 0 || m.TextLines != 0 || m.TextCenterX != 0 || m.FaceCenterX != 0 {
		t.Errorf("empty image layout %+v", m)
	}
}

func TestLineHeightAndRows(t *testing.T) {
	// a box merged over two stacked lines counts as one line of glyph height
	merged := textLine{x0: 0, y0: 0, x1: 200, y1: 100, glyphH: 40}
	if h := lineHeight(merged); h != 48 {
		t.Errorf("merged block height %d, want 48 (1.2 x glyph)", h)
	}
	if h := lineHeight(textLine{y0: 10, y1: 50, glyphH: 40}); h != 40 {
		t.Errorf("caps line height %d", h)
	}
	if h := lineHeight(textLine{y0: 10, y1: 50}); h != 40 {
		t.Errorf("line without glyph stats %d", h)
	}
	rows := textRows([]textLine{
		{x0: 0, y0: 10, x1: 100, y1: 50, glyphH: 40},   // words of one line split by a gap
		{x0: 150, y0: 12, x1: 250, y1: 52, glyphH: 40}, //
		{x0: 0, y0: 80, x1: 100, y1: 120, glyphH: 40},  // second row
		{x0: 300, y0: 15, x1: 340, y1: 30, glyphH: 15}, // small label beside the first row
	})
	if rows != 3 {
		t.Errorf("rows %d, want 3", rows)
	}
}

func TestPlausibleLine(t *testing.T) {
	f := workFrame(solid(480, 270, color.RGBA{20, 30, 70, 255}))
	skin := workFrame(solid(480, 270, color.RGBA{220, 160, 130, 255}))
	base := textLine{x0: 10, y0: 10, x1: 200, y1: 40, glyphs: 6, glyphH: 30, comps: 6, multiRun: 0.8, fill: 0.5}
	tests := []struct {
		name string
		f    *frame
		mod  func(l *textLine)
		want bool
	}{
		{"strong overlay text", f, func(l *textLine) { l.contrast = 0.8 }, true},
		{"weak but letter-like", f, func(l *textLine) { l.contrast = 0.4 }, true},
		{"weak on skin (eyes, teeth)", skin, func(l *textLine) { l.contrast = 0.4 }, false},
		{"strong on skin", skin, func(l *textLine) { l.contrast = 0.8 }, true},
		{"weak blobs without strokes", f, func(l *textLine) { l.contrast = 0.4; l.multiRun = 0.2 }, false},
		{"weak short", f, func(l *textLine) { l.contrast = 0.4; l.glyphs = 3 }, false},
		{"weak stacked blobs", f, func(l *textLine) { l.contrast = 0.4; l.glyphs = 4; l.y1 = 60 }, false},
		{"solid pair (camera lenses)", f, func(l *textLine) { l.contrast = 0.6; l.glyphs = 2; l.fill = 0.8 }, false},
		{"bold pair (VS)", f, func(l *textLine) { l.contrast = 0.7; l.glyphs = 2; l.fill = 0.5 }, true},
		{"synthetic line without stats", f, func(l *textLine) { l.comps = 0; l.contrast = 0 }, true},
	}
	for _, tc := range tests {
		l := base
		tc.mod(&l)
		if got := tc.f.plausibleLine(l); got != tc.want {
			t.Errorf("%s: plausible %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestPlausibleShortStrokeless(t *testing.T) {
	f := workFrame(solid(480, 270, color.RGBA{20, 30, 70, 255}))
	l := textLine{x0: 10, y0: 10, x1: 100, y1: 40, glyphs: 3, glyphH: 30, comps: 3, multiRun: 0, fill: 0.4, contrast: 0.8}
	if f.plausibleLine(l) {
		t.Error("3 stroke-less blobs must not count as text")
	}
	l.multiRun = 0.34
	if !f.plausibleLine(l) {
		t.Error("3 strong glyphs with strokes are text")
	}
}
