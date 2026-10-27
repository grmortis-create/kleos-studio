package scoring

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"kleos/internal/model"
)

// Layout rules of a thumbnail: how big the text and the face are, how much
// text there is, where the face sits and whether text follows the
// channel's style. Thresholds come from the top-creator benchmark (see
// benchmark.go) clamped to safe ranges, so a rebuilt benchmark can move
// them a little but never break them. Phone geometry: in the mobile feed's
// smallest placement (168x94 px, suggested videos) a text line of h% of
// the height is 0.94*h px tall; Apple's minimum text size is 11 pt and
// Material's smallest body text 12 sp, i.e. letters of ~8 px.

// band is a fail / pass / good threshold triple of a metric.
type band struct{ fail, pass, good float64 }

// benchMinQ is the smallest quantile p (multiple of 5) of a metric over
// the benchmark groups with >= 30 thumbnails, clamped to [lo, hi]; def
// when no group has the metric.
func benchMinQ(key string, p int, lo, hi, def float64) float64 {
	b := CurrentBenchmark()
	v, found := math.Inf(1), false
	for _, g := range b.groupIDs() {
		if d, ok := b.Dist(g, key); ok && d.N >= 30 {
			v = math.Min(v, d.Q[min(20, max(0, p/5))])
			found = true
		}
	}
	if !found {
		return def
	}
	return math.Min(hi, math.Max(lo, v))
}

// textSizeBand: fail below the top creators' p10 (6-7.5% of the height,
// letters < ~7 px at 168x94), pass from their p25 (9-12%, ~10 px), full
// points from their median (12-16%).
func textSizeBand() band {
	return band{
		fail: benchMinQ("textHeight", 10, 0.06, 0.075, 0.07),
		pass: benchMinQ("textHeight", 25, 0.09, 0.12, 0.105),
		good: benchMinQ("textHeight", 50, 0.12, 0.16, 0.14),
	}
}

// faceSizeBand: fail below the top creators' p10 (1.2-2.5% of the frame),
// pass from their p25 (3-5%), full points from their median (5-9%).
func faceSizeBand() band {
	return band{
		fail: benchMinQ("faceArea", 10, 0.012, 0.025, 0.018),
		pass: benchMinQ("faceArea", 25, 0.03, 0.05, 0.037),
		good: benchMinQ("faceArea", 50, 0.05, 0.09, 0.06),
	}
}

// Text amount thresholds (estimated words over all lines).
const (
	textWordsWarn = 7  // vidIQ: past six words text gets hard to read on mobile (top creators' p90: 3-5)
	textWordsFail = 11 // a sentence, not a thumbnail headline
)

// glyphAdvance is the average advance of a bold display glyph as a share
// of the letter height; wordAdvance is the glyphs per word incl. the space
// (Greek words are a little longer than English ones).
const (
	glyphAdvance = 0.65
	wordAdvance  = 6.0
)

// TextWordsOf estimates the number of words on a thumbnail from the width
// and height of its text lines (no OCR: ~+-40% per line, min 1 per line).
func TextWordsOf(m *model.ThumbMetrics) int {
	if m == nil || len(m.TextBoxes) == 0 {
		return 0
	}
	ar := aspectOf(m)
	total := 0.0
	for _, b := range m.TextBoxes {
		hPx := b.H / (1 + 2*textBoxPad) // letter height in height units
		if hPx <= 0 {
			continue
		}
		wPx := b.W*ar - 2*textBoxPad*hPx // line width in height units
		chars := math.Max(0, wPx) / (glyphAdvance * hPx)
		total += math.Max(1, chars/wordAdvance)
	}
	return int(math.Round(total))
}

func aspectOf(m *model.ThumbMetrics) float64 {
	switch {
	case m.AspectRatio > 0:
		return m.AspectRatio
	case m.Width > 0 && m.Height > 0:
		return float64(m.Width) / float64(m.Height)
	}
	return 16.0 / 9.0
}

// pctOf formats a 0-1 share as a whole percent.
func pctOf(x float64) string { return fmt.Sprintf("%.0f%%", x*100) }

// phonePx is the height in px of a share of the thumbnail height at the
// 168x94 phone size.
func phonePx(h float64) float64 { return h * 94 }

// scoreTextLayout adds thumbnail.text_size and thumbnail.text_amount.
// judge=false (Shorts, frame grabs) records them as info.
func scoreTextLayout(e *elem, m *model.ThumbMetrics, judge bool, why string) {
	if !HasText(m) {
		e.info("thumbnail.text_size", "No text detected")
		e.info("thumbnail.text_amount", "No text detected")
		return
	}
	th := TextHeightOf(m)
	rows := TextRowsOf(m)
	words := TextWordsOf(m)
	if !judge {
		e.info("thumbnail.text_size", fmt.Sprintf("Tallest text line %s of the height (%s)", pctOf(th), why))
		e.info("thumbnail.text_amount", fmt.Sprintf("%d text line(s), ~%d words (%s)", rows, words, why))
		return
	}
	bd := textSizeBand()
	d := fmt.Sprintf("Tallest text line %s of the height (~%.0f px on a phone)", pctOf(th), phonePx(th))
	if p := benchPct(BenchGlobal, "textHeight", th); p >= 0 {
		d += fmt.Sprintf("; top creators p%.0f", p)
	}
	fixSmall := fmt.Sprintf("Make the main 2-4 words at least ~15%% of the thumbnail height (top creators' median is %s) and remove secondary small text.", pctOf(bd.good))
	small := th < bd.fail
	// A single tiny line at the frame edge is usually a logo, watermark or
	// price tag rather than the headline: warn instead of fail.
	edgeLabel := small && rows == 1 && m.TextCoverage < 0.012 && atEdge(m.TextBoxes, 0.06)
	switch {
	case edgeLabel:
		e.add("thumbnail.text_size", 0.55, model.CheckWarn, d+" - only a small label near the edge (logo or caption?)", "If this is the headline, make it at least ~15% of the height; a small logo is fine next to big main text.")
	case small:
		e.add("thumbnail.text_size", lerp(th, 0.03, bd.fail, 0.05, 0.3), model.CheckFail, d+" - too small to read on a phone", fixSmall)
	case th < bd.pass:
		e.add("thumbnail.text_size", lerp(th, bd.fail, bd.pass, 0.45, 0.75), model.CheckWarn, d+" - small on a phone", fixSmall)
	default:
		e.add("thumbnail.text_size", lerp(th, bd.pass, bd.good, 0.9, 1), model.CheckPass, d, "")
	}

	// --- amount: rows and estimated words
	ad := fmt.Sprintf("%d text line(s), ~%d words", rows, words)
	ratio, status, fix := 1.0, model.CheckPass, ""
	switch {
	case rows >= 5 || words >= textWordsFail:
		ratio, status = 0.2, model.CheckFail
		ad += " - reads like a sentence"
		fix = "Cut the text to one line of 2-4 big words; the title carries the rest."
	case rows == 4 || words >= textWordsWarn:
		ratio, status = 0.5, model.CheckWarn
		ad += " - too much text for a glance"
		fix = "Keep one headline of 2-4 words; drop the extra lines."
	case rows == 3 && th < bd.pass:
		ratio, status = 0.55, model.CheckWarn
		ad += " - several small lines"
		fix = "Merge the lines into one big headline of 2-4 words."
	case rows == 3:
		ratio = 0.9
	}
	e.add("thumbnail.text_amount", ratio, status, ad, fix)
}

// atEdge reports whether every box lies within margin of a frame edge.
func atEdge(boxes []model.Box, margin float64) bool {
	if len(boxes) == 0 {
		return false
	}
	for _, b := range boxes {
		if b.X > margin && b.Y > margin && b.X+b.W < 1-margin && b.Y+b.H < 1-margin {
			return false
		}
	}
	return true
}

// scoreFaceLayout adds thumbnail.face_size and thumbnail.face_position.
func scoreFaceLayout(e *elem, m *model.ThumbMetrics, judge bool, why string) {
	if m.FaceCount == 0 || m.FaceArea <= 0 {
		e.info("thumbnail.face_size", "No face detected")
		e.info("thumbnail.face_position", "No face detected")
		return
	}
	fa := m.FaceArea
	if !judge {
		e.info("thumbnail.face_size", fmt.Sprintf("Largest face %s of the frame (%s)", pctOf(fa), why))
		e.info("thumbnail.face_position", "Not judged ("+why+")")
		return
	}
	bd := faceSizeBand()
	// face height as a share of the frame height (boxes are square in pixels)
	fh := math.Sqrt(fa * aspectOf(m))
	d := fmt.Sprintf("Largest face %s of the frame (%s of the height)", pctOf(fa), pctOf(fh))
	if m.FaceCount > 1 {
		d = fmt.Sprintf("%d faces; largest %s of the frame (%s of the height)", m.FaceCount, pctOf(fa), pctOf(fh))
	}
	if p := benchPct(BenchGlobal, "faceArea", fa); p >= 0 {
		d += fmt.Sprintf("; top creators p%.0f", p)
	}
	fix := "Crop closer: make one expressive face at least a quarter to a third of the thumbnail height."
	switch {
	case fa < bd.fail:
		e.add("thumbnail.face_size", lerp(fa, bd.fail/3, bd.fail, 0.05, 0.3), model.CheckFail, d+" - too small to read the expression on a phone", fix)
	case fa < bd.pass:
		e.add("thumbnail.face_size", lerp(fa, bd.fail, bd.pass, 0.45, 0.75), model.CheckWarn, d+" - small", fix)
	default:
		e.add("thumbnail.face_size", lerp(fa, bd.pass, bd.good, 0.9, 1), model.CheckPass, d, "")
	}

	// --- position of the largest face
	f, ok := largestFace(m)
	if !ok {
		e.info("thumbnail.face_position", "Face position unknown (re-analyse the thumbnail)")
		return
	}
	cx, cy := f.X+f.W/2, f.Y+f.H/2
	if m.FaceCenterX > 0 || m.FaceCenterY > 0 {
		cx, cy = m.FaceCenterX, m.FaceCenterY
	}
	ar := aspectOf(m)
	wPx, hPx := f.W*ar, f.H // in height units: a whole face box is square
	const edge = 0.005
	var issues []string
	ratio := 1.0
	fixes := []string{}
	if (f.X < edge || f.X+f.W > 1-edge) && wPx < 0.75*hPx {
		issues = append(issues, "cut by the side of the frame")
		ratio = math.Min(ratio, 0.4)
		fixes = append(fixes, "move the face fully inside the frame")
	}
	if f.Y+f.H > 1-edge && hPx < 0.75*wPx {
		issues = append(issues, "chin cut by the bottom edge")
		ratio = math.Min(ratio, 0.5)
		fixes = append(fixes, "show the whole face (cropping the top of the head is fine)")
	}
	if stamp := intersectBox(f, model.Box{X: 0.78, Y: 0.8, W: 0.22, H: 0.2}); stamp > 0.2*f.W*f.H {
		issues = append(issues, "under the duration stamp (lower-right corner)")
		ratio = math.Min(ratio, 0.5)
		fixes = append(fixes, "keep the face out of the lower-right corner")
	}
	if len(issues) == 0 {
		switch {
		case cx < 0.12 || cx > 0.88:
			issues = append(issues, "pushed against the side")
			ratio = math.Min(ratio, 0.6)
			fixes = append(fixes, "place the face on the left or right third line")
		case cy > 0.72:
			issues = append(issues, "low in the frame (progress bar and badges)")
			ratio = math.Min(ratio, 0.6)
			fixes = append(fixes, "raise the face so the eyes sit near the upper third")
		}
	}
	where := placement(cx)
	pd := fmt.Sprintf("Face centre at %.0f%% / %.0f%% (%s)", cx*100, cy*100, where)
	if len(issues) > 0 {
		e.add("thumbnail.face_position", ratio, statusFor(ratio), pd+" - "+strings.Join(issues, ", "), capFirst(strings.Join(fixes, "; "))+".")
		return
	}
	e.add("thumbnail.face_position", 1, model.CheckPass, pd, "")
}

// placement names the horizontal position of a point (rule of thirds).
func placement(cx float64) string {
	switch {
	case math.Abs(cx-0.5) <= 0.1:
		return "centred"
	case math.Abs(cx-1.0/3) <= 0.12:
		return "on the left third"
	case math.Abs(cx-2.0/3) <= 0.12:
		return "on the right third"
	case cx < 0.5:
		return "left"
	default:
		return "right"
	}
}

func capFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func intersectBox(a, b model.Box) float64 {
	w := math.Min(a.X+a.W, b.X+b.W) - math.Max(a.X, b.X)
	h := math.Min(a.Y+a.H, b.Y+b.H) - math.Max(a.Y, b.Y)
	if w <= 0 || h <= 0 {
		return 0
	}
	return w * h
}

// ---------------------------------------------------------------------------
// channel text style
// ---------------------------------------------------------------------------

// textStyle summarises the text of a set of thumbnails.
type textStyle struct {
	thumbs, withText int
	height           float64 // median tallest-line height of thumbnails with text
	heightSpread     float64 // (p75 - p25) / median of the heights
	cx, cy           float64 // median text centre
	posSpread        float64 // median distance of the centres to the median centre
}

func styleOf(ms []*model.ThumbMetrics) textStyle {
	var s textStyle
	var hs, xs, ys []float64
	for _, m := range ms {
		if m == nil || metricsEmpty(m) {
			continue
		}
		s.thumbs++
		if !HasText(m) {
			continue
		}
		s.withText++
		if h := TextHeightOf(m); h > 0 {
			hs = append(hs, h)
		}
		if x, y, ok := TextCenterOf(m); ok {
			xs = append(xs, x)
			ys = append(ys, y)
		}
	}
	if len(hs) > 0 {
		s.height = medianF(hs)
		if s.height > 0 {
			s.heightSpread = (quantileF(hs, 0.75) - quantileF(hs, 0.25)) / s.height
		}
	}
	if len(xs) > 0 {
		s.cx, s.cy = medianF(xs), medianF(ys)
		ds := make([]float64, len(xs))
		for i := range xs {
			ds[i] = math.Hypot(xs[i]-s.cx, ys[i]-s.cy)
		}
		s.posSpread = medianF(ds)
	}
	return s
}

func medianF(v []float64) float64 { return quantileF(v, 0.5) }

func quantileF(v []float64, q float64) float64 {
	if len(v) == 0 {
		return 0
	}
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	pos := q * float64(len(s)-1)
	lo := int(math.Floor(pos))
	hi := min(lo+1, len(s)-1)
	return s[lo] + (pos-float64(lo))*(s[hi]-s[lo])
}

// Thresholds of the text consistency rules.
const (
	textStyleMinThumbs = 4    // other thumbnails with text needed for a comparison
	textSizeOffRatio   = 1.8  // size differs by more than this factor = off-style
	textPosOff         = 0.3  // centre farther than this (frame units) = off-style
	textPosLoose       = 0.25 // channel spread above this = no fixed text position
)

// scoreTextConsistency adds thumbnail.text_consistency: this thumbnail's
// text size and position against the channel's typical text style.
func scoreTextConsistency(e *elem, m *model.ThumbMetrics, v *model.Video, p *prepared) {
	var others []*model.ThumbMetrics
	p.others(v.ID, func(o *vinfo) {
		if o.thumb != nil {
			others = append(others, o.thumb)
		}
	})
	st := styleOf(others)
	switch {
	case st.thumbs < textStyleMinThumbs:
		e.info("thumbnail.text_consistency", "Need 4+ other analysed thumbnails of the channel")
		return
	case !HasText(m):
		share := float64(st.withText) / float64(st.thumbs)
		if share >= 0.75 {
			e.add("thumbnail.text_consistency", 0.6, model.CheckWarn, fmt.Sprintf("No text, while %s of the channel's thumbnails carry text", pctOf(share)),
				"Add the channel's usual 2-4 word headline so the video is recognisable in the feed.")
		} else {
			e.info("thumbnail.text_consistency", fmt.Sprintf("No text (the channel uses text in %s of its thumbnails)", pctOf(share)))
		}
		return
	case st.withText < textStyleMinThumbs:
		e.info("thumbnail.text_consistency", fmt.Sprintf("The channel rarely uses text (%d of %d other thumbnails)", st.withText, st.thumbs))
		return
	}
	th := TextHeightOf(m)
	cx, cy, _ := TextCenterOf(m)
	var issues, fixes []string
	ratio := 1.0
	if st.height > 0 && th > 0 {
		if r := th / st.height; r > textSizeOffRatio || r < 1/textSizeOffRatio {
			issues = append(issues, fmt.Sprintf("text %.1fx the size of the channel's usual headline (%s)", r, pctOf(st.height)))
			ratio -= 0.4
			fixes = append(fixes, fmt.Sprintf("use the channel's usual headline size (~%s of the height)", pctOf(st.height)))
		}
	}
	if st.posSpread <= textPosLoose {
		if d := math.Hypot(cx-st.cx, cy-st.cy); d > textPosOff {
			issues = append(issues, fmt.Sprintf("text placed %s, the channel usually puts it %s", region(cx, cy), region(st.cx, st.cy)))
			ratio -= 0.4
			fixes = append(fixes, "keep the headline in the channel's usual place ("+region(st.cx, st.cy)+")")
		}
	}
	base := fmt.Sprintf("Text %s of the height, %s; channel style: %s, %s (%d thumbnails with text)", pctOf(th), region(cx, cy), pctOf(st.height), region(st.cx, st.cy), st.withText)
	if len(issues) == 0 {
		e.add("thumbnail.text_consistency", 1, model.CheckPass, base, "")
		return
	}
	ratio = math.Max(ratio, 0.3)
	e.add("thumbnail.text_consistency", ratio, model.CheckWarn, base+" - "+strings.Join(issues, "; "),
		capFirst(strings.Join(fixes, "; "))+": a consistent text style makes the channel recognisable.")
}

// region names a position of the frame ("top left", "centre" ...).
func region(x, y float64) string {
	v := "middle"
	switch {
	case y < 0.36:
		v = "top"
	case y > 0.64:
		v = "bottom"
	}
	h := "centre"
	switch {
	case x < 0.36:
		h = "left"
	case x > 0.64:
		h = "right"
	}
	switch {
	case v == "middle" && h == "centre":
		return "in the centre"
	case v == "middle":
		return "on the " + h
	case h == "centre":
		return "at the " + v
	}
	return "at the " + v + " " + h
}

// scoreBenchmarkInfo adds the zero-weight thumbnail.benchmark summary.
func scoreBenchmarkInfo(e *elem, m *model.ThumbMetrics) {
	b := CurrentBenchmark()
	if b.Group(BenchGlobal) == nil && b.Group(BenchGreek) == nil {
		e.info("thumbnail.benchmark", "No top-creator benchmark loaded")
		return
	}
	type item struct {
		key, label string
	}
	items := []item{{"textHeight", "text size"}, {"faceArea", "face size"}, {"contrast", "contrast"}, {"colorfulness", "colourfulness"}, {"clutter", "clutter"}}
	var parts []string
	for _, it := range items {
		def, ok := BenchMetricByKey(it.key)
		if !ok {
			continue
		}
		v, has := def.Value(m)
		if !has {
			continue
		}
		g, r := benchPct(BenchGlobal, it.key, v), benchPct(BenchGreek, it.key, v)
		switch {
		case g >= 0 && r >= 0:
			parts = append(parts, fmt.Sprintf("%s p%.0f/p%.0f", it.label, g, r))
		case g >= 0:
			parts = append(parts, fmt.Sprintf("%s p%.0f", it.label, g))
		case r >= 0:
			parts = append(parts, fmt.Sprintf("%s p%.0f", it.label, r))
		}
	}
	if len(parts) == 0 {
		e.info("thumbnail.benchmark", "Nothing comparable with the benchmark")
		return
	}
	e.info("thumbnail.benchmark", "Compared with top creators (global/Greek percentile, higher = more): "+strings.Join(parts, ", "))
}

// Channel text style thresholds.
const (
	chanTextConsistentHi = 0.7 // text in >= 70% of thumbnails = consistent "with text"
	chanTextConsistentLo = 0.3 // text in <= 30% = consistent "without text"
	chanTextSizeSpread   = 0.6 // IQR / median of the text heights
)

// scoreChannelTextStyle adds channel.thumb_text_style: share of thumbnails
// with text, typical text size against the benchmark and the spread of
// size and position. Shorts are ignored (their frames are not designed).
func scoreChannelTextStyle(e *elem, videos []model.Video) {
	var ms []*model.ThumbMetrics
	for i := range videos {
		if t := videos[i].Thumb; t != nil && !videos[i].IsShort && !metricsEmpty(t) {
			ms = append(ms, t)
		}
	}
	st := styleOf(ms)
	if st.thumbs < textStyleMinThumbs {
		e.info("channel.thumb_text_style", "Need 4+ analysed long-form thumbnails")
		return
	}
	share := float64(st.withText) / float64(st.thumbs)
	d := fmt.Sprintf("Text in %s of %d thumbnails", pctOf(share), st.thumbs)
	if st.withText < 3 {
		e.add("channel.thumb_text_style", 1, model.CheckPass, d+" - a consistent no-text style", "")
		return
	}
	d += fmt.Sprintf("; typical text line %s of the height (size spread %.2f, position spread %.2f)", pctOf(st.height), st.heightSpread, st.posSpread)
	bd := textSizeBand()
	ratio, status := 1.0, model.CheckPass
	var issues, fixes []string
	if st.height > 0 && st.height < bd.fail {
		ratio, status = 0.3, model.CheckFail
		issues = append(issues, "the text is typically too small to read on a phone")
		fixes = append(fixes, "make the headline 2-4 words at ~15% of the height")
	}
	if share > chanTextConsistentLo && share < chanTextConsistentHi {
		ratio = math.Min(ratio, 0.6)
		issues = append(issues, "text is used on some thumbnails only")
		fixes = append(fixes, "decide on one style (headline on every thumbnail, or none)")
	}
	if st.heightSpread > chanTextSizeSpread || st.posSpread > textPosLoose {
		ratio = math.Min(ratio, 0.7)
		issues = append(issues, "text size and placement change from video to video")
		fixes = append(fixes, "keep the headline at the same size and place ("+region(st.cx, st.cy)+")")
	}
	if len(issues) == 0 {
		e.add("channel.thumb_text_style", 1, model.CheckPass, d, "")
		return
	}
	if status != model.CheckFail {
		status = model.CheckWarn
	}
	e.add("channel.thumb_text_style", ratio, status, d+" - "+strings.Join(issues, "; "), capFirst(strings.Join(fixes, "; "))+".")
}

// clutterBand: full points up to the international top creators' median
// clutter, pass up to their p75, fail above their p90 (clamped; 0.45 /
// 0.45 / 0.65 without a benchmark, the original hand-set bands). Clutter is
// lower-is-better, so good <= pass <= fail here.
func clutterBand() band {
	q := func(p int, lo, hi, def float64) float64 {
		if d, ok := CurrentBenchmark().Dist(BenchGlobal, "clutter"); ok && d.N >= 30 {
			return math.Min(hi, math.Max(lo, d.Q[p/5]))
		}
		return def
	}
	return band{good: q(50, 0.45, 0.7, 0.45), pass: q(75, 0.45, 0.8, 0.45), fail: q(90, 0.65, 0.9, 0.65)}
}
