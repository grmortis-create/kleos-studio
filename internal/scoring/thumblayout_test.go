package scoring

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"kleos/internal/model"
)

// withText returns goodThumb with one text line of letter height h at (x, y).
func withText(h float64, rows int, x, y float64) *model.ThumbMetrics {
	m := goodThumb()
	m.TextBoxes = nil
	for i := 0; i < rows; i++ {
		m.TextBoxes = append(m.TextBoxes, model.Box{X: x, Y: y + float64(i)*h*1.4, W: 0.4, H: h * 1.16})
	}
	m.TextHeight, m.TextLines = h, rows
	m.TextCoverage = 0.4 * h * 1.16 * float64(rows)
	m.TextCenterX, m.TextCenterY = x+0.2, y+float64(rows)*h*0.7
	return m
}

func withFace(area, cx, cy float64) *model.ThumbMetrics {
	m := goodThumb()
	h := math.Sqrt(area * 16 / 9) // square in pixels
	w := area / h
	m.FaceCount, m.FaceArea = 1, area
	m.Faces = []model.Box{{X: cx - w/2, Y: cy - h/2, W: w, H: h}}
	m.FaceCenterX, m.FaceCenterY = cx, cy
	return m
}

func TestTextSizeRule(t *testing.T) {
	bd := textSizeBand()
	if bd.fail < 0.06 || bd.fail > 0.075 || bd.pass < 0.09 || bd.pass > 0.12 || bd.good <= bd.pass {
		t.Fatalf("text size band %+v outside its clamps", bd)
	}
	tests := []struct {
		name   string
		m      *model.ThumbMetrics
		status string
	}{
		{"big headline", withText(0.16, 1, 0.3, 0.3), model.CheckPass},
		{"p25 headline", withText(bd.pass+0.002, 1, 0.3, 0.3), model.CheckPass},
		{"small", withText((bd.fail+bd.pass)/2, 1, 0.3, 0.3), model.CheckWarn},
		{"tiny captions", withText(0.04, 2, 0.3, 0.4), model.CheckFail},
		{"tiny corner logo", func() *model.ThumbMetrics {
			m := withText(0.035, 1, 0.02, 0.9)
			m.TextBoxes[0].W = 0.12
			m.TextCoverage = 0.005
			return m
		}(), model.CheckWarn},
		{"old analysis: derived from the boxes", func() *model.ThumbMetrics {
			m := withText(0.04, 2, 0.3, 0.4)
			m.TextHeight, m.TextLines = 0, 0
			return m
		}(), model.CheckFail},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			es := ScoreImage(tc.m)
			c := check(t, es, "thumbnail.text_size")
			if c.Status != tc.status {
				t.Errorf("status %s, want %s (%s)", c.Status, tc.status, c.Detail)
			}
			if c.Status != model.CheckPass && c.Fix == "" {
				t.Error("non-passing check without a fix")
			}
			if !strings.Contains(c.Detail, "of the height") {
				t.Errorf("detail must state the measurement: %q", c.Detail)
			}
		})
	}
	// no text: info only, never a penalty
	m := goodThumb()
	m.TextBoxes, m.TextCoverage = nil, 0
	if c := check(t, ScoreImage(m), "thumbnail.text_size"); c.Status != model.CheckInfo {
		t.Errorf("no text = %s", c.Status)
	}
	// frame grabs and Shorts are not judged
	fg := withText(0.04, 2, 0.3, 0.4)
	fg.CustomLikely = false
	if c := check(t, ScoreImage(fg), "thumbnail.text_size"); c.Status != model.CheckInfo {
		t.Errorf("frame grab = %s", c.Status)
	}
	// a failing high-impact rule keeps a thumbnail out of "Optimized"
	if s := ScoreImage(withText(0.04, 1, 0.3, 0.4)).Score; s >= 7 {
		t.Errorf("tiny text thumbnail scored %.1f", s)
	}
}

func TestTextAmountRule(t *testing.T) {
	tests := []struct {
		rows   int
		h      float64
		status string
	}{
		{1, 0.15, model.CheckPass},
		{2, 0.12, model.CheckPass},
		{3, 0.15, model.CheckPass},
		{3, 0.08, model.CheckWarn},
		{4, 0.12, model.CheckWarn},
		{6, 0.08, model.CheckFail},
	}
	for _, tc := range tests {
		t.Run(fmt.Sprintf("%d rows h%.2f", tc.rows, tc.h), func(t *testing.T) {
			m := withText(tc.h, tc.rows, 0.1, 0.05)
			for i := range m.TextBoxes {
				m.TextBoxes[i].W = 0.25 // short lines: rows decide
			}
			c := check(t, ScoreImage(m), "thumbnail.text_amount")
			if c.Status != tc.status {
				t.Errorf("status %s, want %s (%s)", c.Status, tc.status, c.Detail)
			}
		})
	}
	// one very long line of small text reads like a sentence
	m := withText(0.06, 1, 0.02, 0.4)
	m.TextBoxes[0].W = 0.96
	if w := TextWordsOf(m); w < 7 {
		t.Errorf("long small line estimated at %d words", w)
	}
	if c := check(t, ScoreImage(m), "thumbnail.text_amount"); c.Status == model.CheckPass {
		t.Errorf("sentence-long text passed: %s", c.Detail)
	}
}

func TestFaceRules(t *testing.T) {
	bd := faceSizeBand()
	tests := []struct {
		name         string
		m            *model.ThumbMetrics
		size, placed string
	}{
		{"big close-up on a third", withFace(0.12, 0.33, 0.45), model.CheckPass, model.CheckPass},
		{"centred", withFace(0.08, 0.5, 0.4), model.CheckPass, model.CheckPass},
		{"small", withFace((bd.fail+bd.pass)/2, 0.6, 0.4), model.CheckWarn, model.CheckPass},
		{"tiny", withFace(bd.fail/2, 0.6, 0.4), model.CheckFail, model.CheckPass},
		{"under the stamp", withFace(0.05, 0.88, 0.86), model.CheckPass, model.CheckWarn},
		{"low", withFace(0.05, 0.5, 0.8), model.CheckPass, model.CheckWarn},
		{"cut by the side", func() *model.ThumbMetrics {
			m := withFace(0.08, 0.05, 0.4)
			m.Faces[0].X, m.Faces[0].W = 0, 0.08 // half the square face is outside
			m.FaceCenterX = 0.04
			return m
		}(), model.CheckPass, model.CheckWarn},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			es := ScoreImage(tc.m)
			if c := check(t, es, "thumbnail.face_size"); c.Status != tc.size {
				t.Errorf("size %s, want %s (%s)", c.Status, tc.size, c.Detail)
			}
			if c := check(t, es, "thumbnail.face_position"); c.Status != tc.placed {
				t.Errorf("position %s, want %s (%s)", c.Status, tc.placed, c.Detail)
			}
		})
	}
	m := goodThumb()
	m.FaceCount, m.FaceArea = 0, 0
	if c := check(t, ScoreImage(m), "thumbnail.face_size"); c.Status != model.CheckInfo {
		t.Errorf("no face = %s", c.Status)
	}
}

func TestTextConsistencyRules(t *testing.T) {
	c := greekCreator()
	var others []model.Video
	for i := 0; i < 6; i++ {
		th := withText(0.15, 1, 0.05, 0.05) // big headline, top left
		th.DHash = fmt.Sprintf("%016x", uint64(0x1111111111111111)*uint64(i+2))
		others = append(others, model.Video{ID: fmt.Sprintf("o%d", i), Title: fmt.Sprintf("v%d", i), Thumb: th})
	}
	ctx := ctxFor(c, others...)
	tests := []struct {
		name   string
		m      *model.ThumbMetrics
		status string
	}{
		{"same style", withText(0.14, 1, 0.06, 0.06), model.CheckPass},
		{"tiny text elsewhere", withText(0.05, 1, 0.55, 0.75), model.CheckWarn},
		{"no text", func() *model.ThumbMetrics {
			m := goodThumb()
			m.TextBoxes, m.TextCoverage = nil, 0
			return m
		}(), model.CheckWarn},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			v := model.Video{ID: "new", Thumb: tc.m}
			es := ScoreThumbnail(&v, ctx)
			if ch := check(t, es, "thumbnail.text_consistency"); ch.Status != tc.status {
				t.Errorf("status %s, want %s (%s)", ch.Status, tc.status, ch.Detail)
			}
		})
	}
	// too few other thumbnails: info
	v := model.Video{ID: "new", Thumb: withText(0.05, 1, 0.5, 0.5)}
	if ch := check(t, ScoreThumbnail(&v, ctxFor(c, others[:2]...)), "thumbnail.text_consistency"); ch.Status != model.CheckInfo {
		t.Errorf("few thumbnails = %s", ch.Status)
	}
}

func TestChannelTextStyle(t *testing.T) {
	c := greekCreator()
	mk := func(n int, f func(i int) *model.ThumbMetrics) []model.Video {
		var vs []model.Video
		for i := 0; i < n; i++ {
			vs = append(vs, model.Video{ID: fmt.Sprintf("v%d", i), Title: fmt.Sprintf("Βίντεο %d", i), PublishedAt: testNow.Add(-24 * 7 * 3600e9), Thumb: f(i)})
		}
		return vs
	}
	tests := []struct {
		name   string
		videos []model.Video
		status string
	}{
		{"consistent big text", mk(6, func(int) *model.ThumbMetrics { return withText(0.15, 1, 0.05, 0.05) }), model.CheckPass},
		{"consistently tiny text", mk(6, func(int) *model.ThumbMetrics { return withText(0.04, 2, 0.05, 0.05) }), model.CheckFail},
		{"text on half", mk(6, func(i int) *model.ThumbMetrics {
			if i%2 == 0 {
				m := goodThumb()
				m.TextBoxes, m.TextCoverage = nil, 0
				return m
			}
			return withText(0.15, 1, 0.05, 0.05)
		}), model.CheckWarn},
		{"no text at all", mk(6, func(int) *model.ThumbMetrics {
			m := goodThumb()
			m.TextBoxes, m.TextCoverage = nil, 0
			return m
		}), model.CheckPass},
		{"size and place vary", mk(6, func(i int) *model.ThumbMetrics {
			return withText([]float64{0.08, 0.2, 0.11, 0.25, 0.09, 0.3}[i], 1, float64(i%3)*0.3, float64(i%2)*0.6)
		}), model.CheckWarn},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			es := scoreChannelElement(c, tc.videos, ctxFor(c, tc.videos...))
			if ch := check(t, es, "channel.thumb_text_style"); ch.Status != tc.status {
				t.Errorf("status %s, want %s (%s)", ch.Status, tc.status, ch.Detail)
			}
		})
	}
}

func TestBenchmarkDefault(t *testing.T) {
	b := DefaultBenchmark()
	for _, g := range []string{BenchGlobal, BenchGreek} {
		grp := b.Group(g)
		if grp == nil || grp.Thumbs < 200 || len(grp.Channels) < 10 {
			t.Fatalf("embedded benchmark group %s missing or small: %+v", g, grp)
		}
		for _, def := range BenchMetrics {
			d, ok := b.Dist(g, def.Key)
			if !ok || d.N < 30 {
				t.Errorf("%s/%s: distribution missing (%+v)", g, def.Key, d)
				continue
			}
			if !(d.P10 <= d.P25 && d.P25 <= d.P50 && d.P50 <= d.P75 && d.P75 <= d.P90) {
				t.Errorf("%s/%s: percentiles not ordered %+v", g, def.Key, d)
			}
		}
	}
	// sanity of what was learned: top creators' main text is big, faces are large
	if d, _ := b.Dist(BenchGlobal, "textHeight"); d.P50 < 0.1 || d.P50 > 0.25 {
		t.Errorf("median text height of top creators %.3f", d.P50)
	}
	if d, _ := b.Dist(BenchGlobal, "faceArea"); d.P50 < 0.03 || d.P50 > 0.15 {
		t.Errorf("median face area of top creators %.3f", d.P50)
	}
}

func TestBenchPercentileAndSet(t *testing.T) {
	d := NewBenchDist([]float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11})
	tests := []struct{ v, want float64 }{{0, 0}, {1, 0}, {6, 50}, {11, 100}, {12, 100}, {3.5, 25}}
	for _, tc := range tests {
		if got := d.Percentile(tc.v); math.Abs(got-tc.want) > 0.5 {
			t.Errorf("percentile(%v) = %v, want %v", tc.v, got, tc.want)
		}
	}
	ties := NewBenchDist([]float64{1, 1, 1, 1, 1, 1, 1, 2, 2, 3})
	if p := ties.Percentile(1); p < 25 || p > 40 {
		t.Errorf("tied percentile %v", p)
	}
	if (BenchDist{}).Percentile(1) != -1 {
		t.Error("empty distribution must be -1")
	}
	for _, tc := range []struct {
		better string
		pct    float64
		want   string
	}{{BetterHigher, 80, "good"}, {BetterHigher, 30, "typical"}, {BetterHigher, 15, "weak"}, {BetterHigher, 3, "poor"},
		{BetterLower, 95, "poor"}, {BetterBand, 50, "typical"}, {BetterBand, 97, "unusual"}, {BetterHigher, -1, "n/a"}} {
		if got := verdict(tc.better, tc.pct); got != tc.want {
			t.Errorf("verdict(%s, %v) = %s, want %s", tc.better, tc.pct, got, tc.want)
		}
	}

	// a custom benchmark moves the thresholds within their clamps
	t.Cleanup(func() { _ = SetBenchmark(nil) })
	var hs []float64
	for i := 0; i < 100; i++ {
		hs = append(hs, 0.2+float64(i)*0.002)
	}
	custom := &Benchmark{Version: 1, Groups: map[string]*BenchGroup{BenchGlobal: {Label: "x", Thumbs: 100, Metrics: map[string]BenchDist{"textHeight": NewBenchDist(hs)}}}}
	if err := SetBenchmark(custom); err != nil {
		t.Fatal(err)
	}
	if bd := textSizeBand(); bd.fail != 0.075 || bd.pass != 0.12 || bd.good != 0.16 {
		t.Errorf("clamped band %+v", bd)
	}
	if err := SetBenchmark(&Benchmark{}); err == nil {
		t.Error("empty benchmark must be rejected")
	}
	if CurrentBenchmark() != custom {
		t.Error("rejected benchmark replaced the active one")
	}
	_ = SetBenchmark(nil)
	if CurrentBenchmark() != DefaultBenchmark() {
		t.Error("nil must restore the default")
	}
	// the info check summarises the comparison
	es := ScoreImage(withText(0.05, 1, 0.3, 0.3))
	if c := check(t, es, "thumbnail.benchmark"); c.Status != model.CheckInfo || !strings.Contains(c.Detail, "text size p") {
		t.Errorf("benchmark info %+v", c)
	}
}
