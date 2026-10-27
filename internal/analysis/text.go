package analysis

import (
	"math"
	"sort"

	"kleos/internal/model"
)

// Text detection without OCR.
//
// Thumbnail text is big, bold, flat-colored and high-contrast. We look for
// it like a stroke-width-transform detector does, on the 480 px work frame:
//
//  1. Local-contrast binarization at two window sizes (h/20 and h/7) of
//     the luma (both polarities: light on dark, dark on light) and of the
//     HSV chroma (colored text on a neutral backdrop, e.g. yellow on a grey
//     sky): a pixel is "ink" when it exceeds the local mean by > textK.
//     Six masks in total.
//  2. 4-connected components of every mask, kept as glyph candidates when
//     their height (3-50% of the frame), fill ratio, aspect, flat ink
//     (luma spread of interior pixels), stroke-width consistency (3-4
//     chamfer distance transform: ridge distances of a glyph are nearly
//     constant, those of photo blobs are not) and contrast against the
//     rest of their box (>= 0.25) look like type. Border-touching
//     components are dropped.
//  3. Candidates with similar height, stroke width and ink color that
//     overlap vertically and are less than 0.8 glyph heights apart are
//     chained into lines. Wide components count as several glyphs when
//     they show enough vertical strokes (bold letters touch at 480 px). A
//     line is kept when it looks like type: >= 3 glyphs (2 if large and
//     regular), consistent heights and strokes, tops or bottoms aligned,
//     letter-like median aspect and fill, median contrast >= 0.31.
//  4. Lines from the six masks are merged (IoU / containment), lines that
//     sit inside a detected face (eyes and mouth look like glyph pairs) are
//     dropped, boxes are padded by 8% of their height.
//
// TextCoverage is the union area of the line boxes over the image area.
// TextHeight is the letter height of the tallest line over the image
// height (the unpadded line box, capped at 1.2x the line's median glyph
// height so two stacked lines merged by one mask never count as one giant
// line). TextLines counts rows: lines that share most of their vertical
// extent and have similar heights are one row. TextCenterX/Y is the
// area-weighted centroid of the padded boxes.
// Tuned on real thumbnails: big overlay text (white, yellow, outlined,
// Greek or Latin) is found reliably; small captions (< 3% of the height),
// thin or heavily textured lettering are missed; busy photos (machinery,
// cars, crowds) produce occasional small false boxes.
const (
	textK               = 0.12 // luma difference to the local mean that makes "ink"
	textMinHFrac        = 0.03 // smallest glyph height as a share of the frame height
	textMinHPx          = 7
	textMaxHFrac        = 0.5
	textMaxWFrac        = 0.7
	textMaxCV           = 0.6  // stroke-width coefficient of variation of a glyph
	textMaxInkStd       = 0.13 // luma std inside a glyph (flat fill)
	textLineGap         = 0.8  // max gap between glyphs, x glyph height
	textHeightRat       = 1.6  // max height ratio of neighbours
	textStrokeRat       = 2.0  // max stroke-width ratio of neighbours
	textColorDist       = 0.22 // max RGB distance of neighbour glyph colors
	textMaxLines        = 12
	textPadFrac         = 0.08
	textMaxComps        = 4000 // safety cap on candidates per mask
	textMinOverlap      = 0.6  // vertical overlap of neighbours, x smaller height
	textMinBgContrast   = 0.25 // ink vs. box background luma difference
	textMaxBgStd        = 0.36 // luma std of the box background
	textMinLineContrast = 0.31 // median glyph contrast of a line
	glyphAspect         = 0.8  // width / height of a typical bold glyph
)

type textComp struct {
	x0, y0, x1, y1 int // bbox, half-open
	area           int
	sw             float64 // mean ridge distance (half stroke width, px)
	cv             float64 // ridge distance coefficient of variation
	r, g, b        float64 // mean ink color
	contrast       float64 // ink vs. box background luma difference
	runs           int     // max ink runs across rows at 1/3, 1/2, 2/3 of the height
}

func (c *textComp) w() int        { return c.x1 - c.x0 }
func (c *textComp) h() int        { return c.y1 - c.y0 }
func (c *textComp) fill() float64 { return float64(c.area) / float64(c.w()*c.h()) }

type textLine struct {
	x0, y0, x1, y1 int
	glyphs         int
	glyphH         int // median glyph height (px): the letter size of the line

	// statistics of the line's components (precision filters, debugging)
	comps    int
	multiRun float64 // share of components with >= 2 ink runs across a row (letter strokes)
	fill     float64 // median fill ratio
	contrast float64 // median ink vs. background contrast
	r, g, b  float64 // mean ink colour
}

// textLines finds candidate text lines (pixel coordinates of the frame).
// See the package comment of text.go for the method.
func (f *frame) textLines() []textLine {
	w, h := f.w, f.h
	if w < 32 || h < 24 {
		return nil
	}
	ws := &textWorkspace{
		f: f, w: w, h: h,
		mask:  make([]bool, w*h),
		label: make([]int32, w*h),
		dist:  make([]int32, w*h),
	}
	// Channels: luma (both polarities) and HSV chroma (colored text on a
	// neutral backdrop, e.g. yellow on a grey sky, where luma barely differs).
	chroma := make([]float32, w*h)
	for i := range chroma {
		r, g, b := f.r[i], f.g[i], f.b[i]
		chroma[i] = max(r, g, b) - min(r, g, b)
	}
	integral := make([]float64, (w+1)*(h+1))
	mean := make([]float32, w*h)
	var lines []textLine
	for _, ch := range []struct {
		plane      []float32
		polarities []bool
	}{{f.y, []bool{true, false}}, {chroma, []bool{true}}} {
		ws.ch = ch.plane
		for y := 0; y < h; y++ {
			var row float64
			for x := 0; x < w; x++ {
				row += float64(ch.plane[y*w+x])
				integral[(y+1)*(w+1)+x+1] = integral[y*(w+1)+x+1] + row
			}
		}
		for _, rDiv := range []int{20, 7} {
			localMean(integral, w, h, max(3, h/rDiv), mean)
			for _, bright := range ch.polarities {
				if bright {
					for i, v := range ch.plane {
						ws.mask[i] = v > mean[i]+textK
					}
				} else {
					for i, v := range ch.plane {
						ws.mask[i] = v < mean[i]-textK
					}
				}
				lines = append(lines, groupLines(ws.components(), w, h)...)
			}
		}
	}
	return mergeLines(lines)
}

// detectText returns normalized text line boxes and their union coverage.
// Lines mostly inside one of the faces are ignored.
func (f *frame) detectText(faces []model.Box) ([]model.Box, float64) {
	tr := f.textBoxes(f.textLines(), faces)
	return tr.boxes, tr.coverage
}

// textResult is the text layout of a frame.
type textResult struct {
	boxes    []model.Box // padded line boxes, top to bottom
	coverage float64     // union area of the boxes / frame area
	height   float64     // tallest text row / frame height (unpadded letters)
	rows     int         // text rows (lines side by side on one baseline count once)
	cx, cy   float64     // area-weighted centroid of the boxes (0-1)
}

// textBoxes drops lines inside faces (eyes and mouths look like glyph
// pairs), pads the rest and computes their union coverage and layout.
func (f *frame) textBoxes(lines []textLine, faces []model.Box) textResult {
	w, h := f.w, f.h
	var kept []textLine
	for _, l := range lines {
		if !f.plausibleLine(l) {
			continue
		}
		lb := model.Box{X: float64(l.x0) / float64(w), Y: float64(l.y0) / float64(h),
			W: float64(l.x1-l.x0) / float64(w), H: float64(l.y1-l.y0) / float64(h)}
		inFace := false
		for _, fb := range faces {
			if intersectArea(lb, fb) > 0.5*lb.W*lb.H {
				inFace = true
				break
			}
		}
		if !inFace {
			kept = append(kept, l)
		}
	}
	lines = kept
	if len(lines) > textMaxLines {
		sort.Slice(lines, func(i, j int) bool {
			return (lines[i].x1-lines[i].x0)*(lines[i].y1-lines[i].y0) > (lines[j].x1-lines[j].x0)*(lines[j].y1-lines[j].y0)
		})
		lines = lines[:textMaxLines]
	}
	sort.Slice(lines, func(i, j int) bool {
		if lines[i].y0 != lines[j].y0 {
			return lines[i].y0 < lines[j].y0
		}
		return lines[i].x0 < lines[j].x0
	})
	var tr textResult
	if len(lines) == 0 {
		return tr
	}
	cover := make([]bool, w*h)
	covered := 0
	tr.boxes = make([]model.Box, 0, len(lines))
	var ax, ay, at float64
	for _, l := range lines {
		pad := int(math.Round(textPadFrac * float64(l.y1-l.y0)))
		x0, y0 := max(0, l.x0-pad), max(0, l.y0-pad)
		x1, y1 := min(w, l.x1+pad), min(h, l.y1+pad)
		tr.boxes = append(tr.boxes, model.Box{
			X: round4(float64(x0) / float64(w)), Y: round4(float64(y0) / float64(h)),
			W: round4(float64(x1-x0) / float64(w)), H: round4(float64(y1-y0) / float64(h)),
		})
		a := float64((x1 - x0) * (y1 - y0))
		ax += a * float64(x0+x1) / 2
		ay += a * float64(y0+y1) / 2
		at += a
		for y := y0; y < y1; y++ {
			row := cover[y*w : y*w+w]
			for x := x0; x < x1; x++ {
				if !row[x] {
					row[x] = true
					covered++
				}
			}
		}
		tr.height = math.Max(tr.height, float64(lineHeight(l))/float64(h))
	}
	tr.coverage = round4(float64(covered) / float64(w*h))
	tr.height = round4(tr.height)
	tr.rows = textRows(lines)
	if at > 0 {
		tr.cx, tr.cy = round4(ax/at/float64(w)), round4(ay/at/float64(h))
	}
	return tr
}

// Precision filter for text lines (tuned on 300+ thumbnails of top
// creators, 2026-10). Designed overlay text (white or yellow with an
// outline, plates, shadows) has a median glyph contrast >= 0.55. Weaker
// lines are in-scene text (logos, signs, screens) or look-alikes: eyes and
// teeth of faces the face detector missed, gold statues, windows, people
// in red clothes. A weak line is kept only when it sits on little skin
// colour, its components show letter strokes (>= 2 ink runs across a row
// in half of them), it has 4+ glyphs or a contrast >= 0.45, and its box
// is not much taller than its glyphs (stacked blobs; lines of 6+ glyphs
// with contrast >= 0.45 are exempt: food and wood backdrops of Greek
// cooking titles stretch their boxes). Two-glyph lines need
// strong contrast and letter-like fill (two dark circles are a camera, not
// "OO"); lines of up to 3 glyphs need at least one glyph with strokes.
const (
	textStrongContrast = 0.55
	textWeakContrast   = 0.45
	textMaxSkin        = 0.35
	textMinMultiRun    = 0.5
	textMaxPairFill    = 0.72
	textMaxHeightRatio = 1.3
)

// plausibleLine applies the precision filter above.
func (f *frame) plausibleLine(l textLine) bool {
	if l.comps == 0 { // not produced by validateLine (synthetic): keep
		return true
	}
	if l.glyphs <= 2 && (l.contrast < textStrongContrast || l.fill > textMaxPairFill) {
		return false
	}
	if l.glyphs <= 3 && l.multiRun == 0 {
		return false // short and not one glyph with letter strokes: limbs, hair, stripes
	}
	if l.contrast >= textStrongContrast {
		return true
	}
	if l.multiRun < textMinMultiRun || (l.glyphs < 4 && l.contrast < textWeakContrast) {
		return false
	}
	long := l.glyphs >= 6 && l.contrast >= textWeakContrast
	if !long && l.glyphH > 0 && float64(l.y1-l.y0) > textMaxHeightRatio*float64(l.glyphH) {
		return false
	}
	return f.skinShare(l) < textMaxSkin
}

// lineHeight is the letter height of a line in pixels: the height of its
// box, but at most 1.2x the median glyph height. Masks of different window
// sizes can merge a line with parts of its neighbours into one box; the
// glyph height keeps such a block from counting as one giant line (caps
// lines are as tall as their glyphs, ascenders and descenders of mixed
// case stay within the 1.2x allowance of the median glyph).
func lineHeight(l textLine) int {
	lh := l.y1 - l.y0
	if l.glyphH > 0 {
		lh = min(lh, int(math.Round(1.2*float64(l.glyphH))))
	}
	return lh
}

// textRows counts text rows: lines that share most of their vertical
// extent (words of one line split by a wide gap or a face) are one row.
func textRows(lines []textLine) int {
	n := len(lines)
	parent := make([]int, n)
	for i := range parent {
		parent[i] = i
	}
	find := func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	for i := 0; i < n; i++ {
		a := lines[i]
		ah := lineHeight(a)
		for j := i + 1; j < n; j++ {
			b := lines[j]
			bh := lineHeight(b)
			ov := min(a.y1, b.y1) - max(a.y0, b.y0)
			if float64(ov) >= 0.5*float64(min(ah, bh)) && float64(max(ah, bh)) <= 1.6*float64(min(ah, bh)) {
				parent[find(j)] = find(i)
			}
		}
	}
	rows := 0
	for i := range parent {
		if find(i) == i {
			rows++
		}
	}
	return rows
}

// localMean writes the box-filter mean of radius r (from an integral image) to out.
func localMean(integral []float64, w, h, r int, out []float32) {
	stride := w + 1
	for y := 0; y < h; y++ {
		y0, y1 := max(0, y-r), min(h, y+r+1)
		for x := 0; x < w; x++ {
			x0, x1 := max(0, x-r), min(w, x+r+1)
			s := integral[y1*stride+x1] - integral[y0*stride+x1] - integral[y1*stride+x0] + integral[y0*stride+x0]
			out[y*w+x] = float32(s / float64((y1-y0)*(x1-x0)))
		}
	}
}

type textWorkspace struct {
	f     *frame
	ch    []float32 // channel the mask was computed on (contrast, flatness)
	w, h  int
	mask  []bool
	label []int32
	dist  []int32
	stack []int32
	pix   []int32
}

// components labels the mask and returns glyph candidates.
func (ws *textWorkspace) components() []textComp {
	w, h := ws.w, ws.h
	ws.distanceTransform()
	for i := range ws.label {
		ws.label[i] = 0
	}
	minH := max(textMinHPx, int(textMinHFrac*float64(h)))
	maxH := int(textMaxHFrac * float64(h))
	maxW := int(textMaxWFrac * float64(w))
	w32 := int32(w)
	var out []textComp
	next := int32(0)
	for start := range ws.mask {
		if !ws.mask[start] || ws.label[start] != 0 {
			continue
		}
		next++
		ws.pix = ws.pix[:0]
		ws.stack = append(ws.stack[:0], int32(start))
		ws.label[start] = next
		x0, y0, x1, y1 := w, h, 0, 0
		border := false
		for len(ws.stack) > 0 {
			p := ws.stack[len(ws.stack)-1]
			ws.stack = ws.stack[:len(ws.stack)-1]
			ws.pix = append(ws.pix, p)
			x, y := int(p%w32), int(p/w32)
			x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x+1), max(y1, y+1)
			if x == 0 || y == 0 || x == w-1 || y == h-1 {
				border = true
			}
			if x > 0 && ws.mask[p-1] && ws.label[p-1] == 0 {
				ws.label[p-1] = next
				ws.stack = append(ws.stack, p-1)
			}
			if x < w-1 && ws.mask[p+1] && ws.label[p+1] == 0 {
				ws.label[p+1] = next
				ws.stack = append(ws.stack, p+1)
			}
			if y > 0 && ws.mask[p-w32] && ws.label[p-w32] == 0 {
				ws.label[p-w32] = next
				ws.stack = append(ws.stack, p-w32)
			}
			if y < h-1 && ws.mask[p+w32] && ws.label[p+w32] == 0 {
				ws.label[p+w32] = next
				ws.stack = append(ws.stack, p+w32)
			}
		}
		bw, bh := x1-x0, y1-y0
		area := len(ws.pix)
		if border || bh < minH || bh > maxH || bw > maxW || area < 15 {
			continue
		}
		fill := float64(area) / float64(bw*bh)
		aspect := float64(bw) / float64(bh)
		if fill < 0.1 || fill > 0.95 || aspect > 8 || aspect < 0.06 {
			continue
		}
		// Ink color and flatness from interior pixels (>= 2 px inside the
		// glyph, free of anti-aliasing; thin strokes fall back to all
		// pixels without the flatness test) and stroke width from ridge
		// pixels (local maxima of the distance map).
		var sum, sq float64
		var all, in [5]float64 // r, g, b, y, y^2 sums
		n, ni := 0, 0
		for _, p := range ws.pix {
			yv := float64(ws.ch[p])
			px := [5]float64{float64(ws.f.r[p]), float64(ws.f.g[p]), float64(ws.f.b[p]), yv, yv * yv}
			d := ws.dist[p]
			for k := range px {
				all[k] += px[k]
			}
			if d >= 6 {
				for k := range px {
					in[k] += px[k]
				}
				ni++
			}
			x, y := int(p%w32), int(p/w32)
			if (x > 0 && ws.dist[p-1] > d) || (x < w-1 && ws.dist[p+1] > d) ||
				(y > 0 && ws.dist[p-w32] > d) || (y < h-1 && ws.dist[p+w32] > d) {
				continue
			}
			v := float64(d) / 3
			sum += v
			sq += v * v
			n++
		}
		ink, cnt := all, float64(area)
		if ni >= 8 {
			ink, cnt = in, float64(ni)
			my := ink[3] / cnt
			if sd := math.Sqrt(math.Max(0, ink[4]/cnt-my*my)); sd > textMaxInkStd {
				continue
			}
		}
		if n == 0 {
			continue
		}
		mean := sum / float64(n)
		cv := math.Sqrt(math.Max(0, sq/float64(n)-mean*mean)) / mean
		stroke := 2 * mean / float64(bh)
		if cv > textMaxCV || stroke < 0.035 || stroke > 0.5 {
			continue
		}
		inkY := ink[3] / cnt
		// Background inside the glyph box: thumbnail text sits on a fairly
		// flat backdrop (plate, outline, shadow, sky) and contrasts with it.
		var bs, bss float64
		nb := 0
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				i := y*w + x
				if ws.label[i] == next {
					continue
				}
				v := float64(ws.ch[i])
				bs += v
				bss += v * v
				nb++
			}
		}
		bgContrast, bgStd := 1.0, 0.0
		if nb > 0 {
			bm := bs / float64(nb)
			bgContrast = math.Abs(inkY - bm)
			bgStd = math.Sqrt(math.Max(0, bss/float64(nb)-bm*bm))
		}
		if bgContrast < textMinBgContrast || bgStd > textMaxBgStd {
			continue
		}
		runs := 0
		for _, fr := range [3]float64{1.0 / 3, 0.5, 2.0 / 3} {
			y := y0 + int(fr*float64(bh))
			r, in := 0, false
			for x := x0; x < x1; x++ {
				ink := ws.label[y*w+x] == next
				if ink && !in {
					r++
				}
				in = ink
			}
			runs = max(runs, r)
		}
		out = append(out, textComp{x0: x0, y0: y0, x1: x1, y1: y1, area: area, sw: mean, cv: cv,
			r: ink[0] / cnt, g: ink[1] / cnt, b: ink[2] / cnt, contrast: bgContrast, runs: runs})
		if len(out) >= textMaxComps {
			break
		}
	}
	return out
}

// distanceTransform computes a 3-4 chamfer distance of every mask pixel to
// the nearest background pixel (pixels outside the image count as background).
func (ws *textWorkspace) distanceTransform() {
	w, h := ws.w, ws.h
	d := ws.dist
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := y*w + x
			if !ws.mask[i] {
				d[i] = 0
				continue
			}
			if x == 0 || y == 0 || x == w-1 {
				d[i] = 3
				continue
			}
			d[i] = min(d[i-1]+3, d[i-w]+3, d[i-w-1]+4, d[i-w+1]+4)
		}
	}
	for y := h - 1; y >= 0; y-- {
		for x := w - 1; x >= 0; x-- {
			i := y*w + x
			if d[i] == 0 {
				continue
			}
			if x == w-1 || y == h-1 || x == 0 {
				d[i] = 3
				continue
			}
			d[i] = min(d[i], d[i+1]+3, d[i+w]+3, d[i+w+1]+4, d[i+w-1]+4)
		}
	}
}

// groupLines chains glyph candidates into horizontal text lines.
func groupLines(comps []textComp, w, h int) []textLine {
	n := len(comps)
	if n == 0 {
		return nil
	}
	sort.Slice(comps, func(i, j int) bool { return comps[i].x0 < comps[j].x0 })
	parent := make([]int, n)
	for i := range parent {
		parent[i] = i
	}
	find := func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	// comps are sorted by x0: once b starts farther right of a than the
	// largest allowed gap, no later component can join a.
	maxGap := int(textLineGap * textMaxHFrac * float64(h))
	for i := 0; i < n; i++ {
		a := &comps[i]
		for j := i + 1; j < n; j++ {
			b := &comps[j]
			if b.x0-a.x1 > maxGap {
				break
			}
			hmax, hmin := max(a.h(), b.h()), min(a.h(), b.h())
			if float64(hmax) > textHeightRat*float64(hmin) {
				continue
			}
			if ov := min(a.y1, b.y1) - max(a.y0, b.y0); float64(ov) < textMinOverlap*float64(hmin) {
				continue
			}
			gap := max(a.x0, b.x0) - min(a.x1, b.x1)
			if float64(gap) > textLineGap*float64(hmax) {
				continue
			}
			if gap < 0 && float64(-gap) > 0.5*float64(min(a.w(), b.w())) {
				continue // heavily overlapping horizontally: stacked, not side by side
			}
			if math.Max(a.sw, b.sw) > textStrokeRat*math.Min(a.sw, b.sw) {
				continue
			}
			if dr, dg, db := a.r-b.r, a.g-b.g, a.b-b.b; math.Sqrt(dr*dr+dg*dg+db*db) > textColorDist {
				continue
			}
			parent[find(j)] = find(i)
		}
	}
	groups := map[int][]int{}
	for i := 0; i < n; i++ {
		r := find(i)
		groups[r] = append(groups[r], i)
	}
	var lines []textLine
	for _, idx := range groups {
		l, why := validateLine(comps, idx, h)
		if why == "" {
			lines = append(lines, l)
		}
	}
	return lines
}

// validateLine decides whether a group of glyph candidates looks like a
// line of type; it returns the line and "" or the reason of rejection.
func validateLine(comps []textComp, idx []int, h int) (textLine, string) {
	l := textLine{x0: math.MaxInt, y0: math.MaxInt}
	var hs, asp, fills, tops, bottoms, sws, cons []float64
	area := 0
	maxCV := 0.0
	regular := 0 // components shaped like one glyph
	for _, i := range idx {
		c := &comps[i]
		l.x0, l.y0, l.x1, l.y1 = min(l.x0, c.x0), min(l.y0, c.y0), max(l.x1, c.x1), max(l.y1, c.y1)
		area += c.area
		// Bold type with tight kerning merges letters at 480 px: estimate
		// how many glyphs a wide component holds (bold caps ~0.8 h wide).
		a := float64(c.w()) / float64(c.h())
		n := max(1, int(math.Round(a/glyphAspect)))
		if n > 1 && c.runs < n+1 {
			n = 1 // wide but without letter strokes: a bar or a blob, not a word
		}
		l.glyphs += n
		if n == 1 && a >= 0.3 && a <= 1.2 {
			regular++
		}
		hs = append(hs, float64(c.h()))
		asp = append(asp, a/float64(n))
		fills = append(fills, c.fill())
		tops = append(tops, float64(c.y0))
		bottoms = append(bottoms, float64(c.y1))
		sws = append(sws, c.sw)
		cons = append(cons, c.contrast)
		maxCV = math.Max(maxCV, c.cv)
	}
	l.comps = len(idx)
	multi := 0
	for _, i := range idx {
		c := &comps[i]
		if c.runs >= 2 {
			multi++
		}
		l.r += c.r / float64(len(idx))
		l.g += c.g / float64(len(idx))
		l.b += c.b / float64(len(idx))
	}
	l.multiRun = float64(multi) / float64(len(idx))
	l.fill, l.contrast = median(fills), median(cons)
	if l.glyphs < 2 {
		return l, "single"
	}
	lw, lh := l.x1-l.x0, l.y1-l.y0
	medH := median(hs)
	l.glyphH = int(math.Round(medH))
	if len(idx) == 1 {
		// One blob holding a whole word: needs clear letter structure.
		c := &comps[idx[0]]
		if l.glyphs < 3 || c.runs < 3 || c.cv > 0.45 || c.fill() < 0.25 || c.fill() > 0.75 ||
			c.contrast < 0.4 || medH < 0.08*float64(h) {
			return l, "blob"
		}
		return l, ""
	}
	if density := float64(area) / float64(lw*lh); density < 0.12 || density > 0.8 {
		return l, "density"
	}
	if float64(lw) < 1.3*medH {
		return l, "narrow"
	}
	if ma := median(asp); ma < 0.25 || ma > 1.5 {
		return l, "aspect"
	}
	if mf := median(fills); mf < 0.2 || mf > 0.82 {
		return l, "fill"
	}
	if cvOf(hs) > 0.35 {
		return l, "heights"
	}
	if median(cons) < textMinLineContrast {
		return l, "contrast"
	}
	if cvOf(sws) > 0.45 {
		return l, "strokes"
	}
	// Type sits on a baseline (or a cap line): most glyphs share their
	// bottom (descenders excepted) or their top (ascenders excepted).
	if len(idx) > 2 && alignedShare(bottoms, 0.12*medH) < 0.6 && alignedShare(tops, 0.12*medH) < 0.6 {
		return l, "alignment"
	}
	if len(idx) == 2 && (math.Abs(tops[0]-tops[1]) > 0.12*medH+0.5 && math.Abs(bottoms[0]-bottoms[1]) > 0.12*medH+0.5) {
		return l, "alignment"
	}
	if len(idx) == 2 && regular == 0 {
		return l, "pair-shape"
	}
	if l.glyphs == 2 && (maxCV > 0.45 || medH < 0.07*float64(h)) {
		return l, "pair"
	}
	return l, ""
}

// alignedShare is the share of values within tol of their median.
func alignedShare(v []float64, tol float64) float64 {
	m := median(v)
	n := 0
	for _, x := range v {
		if math.Abs(x-m) <= tol+0.5 {
			n++
		}
	}
	return float64(n) / float64(len(v))
}

func median(v []float64) float64 {
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	return s[len(s)/2]
}

func stdOf(v []float64) float64 {
	var s, sq float64
	for _, x := range v {
		s += x
		sq += x * x
	}
	n := float64(len(v))
	m := s / n
	return math.Sqrt(math.Max(0, sq/n-m*m))
}

func cvOf(v []float64) float64 {
	var s float64
	for _, x := range v {
		s += x
	}
	m := s / float64(len(v))
	if m == 0 {
		return 0
	}
	return stdOf(v) / m
}

// mergeLines unions overlapping line boxes found in different masks.
func mergeLines(lines []textLine) []textLine {
	for changed := true; changed; {
		changed = false
		for i := 0; i < len(lines) && !changed; i++ {
			for j := i + 1; j < len(lines); j++ {
				a, b := lines[i], lines[j]
				iw := min(a.x1, b.x1) - max(a.x0, b.x0)
				ih := min(a.y1, b.y1) - max(a.y0, b.y0)
				if iw <= 0 || ih <= 0 {
					continue
				}
				inter := float64(iw * ih)
				aa := float64((a.x1 - a.x0) * (a.y1 - a.y0))
				ba := float64((b.x1 - b.x0) * (b.y1 - b.y0))
				if inter/(aa+ba-inter) < 0.3 && inter/math.Min(aa, ba) < 0.6 {
					continue
				}
				m := a // keep the statistics of the line with more glyphs
				if b.glyphs > a.glyphs {
					m = b
				}
				m.x0, m.y0, m.x1, m.y1 = min(a.x0, b.x0), min(a.y0, b.y0), max(a.x1, b.x1), max(a.y1, b.y1)
				m.glyphH = max(a.glyphH, b.glyphH)
				// the same glyphs seen in another channel: the clearest view counts
				m.contrast = math.Max(a.contrast, b.contrast)
				m.multiRun = math.Max(a.multiRun, b.multiRun)
				lines[i] = m
				lines = append(lines[:j], lines[j+1:]...)
				changed = true
				break
			}
		}
	}
	return lines
}

// isSkin is the Peer/Kovac uniform-daylight RGB skin rule (0-1 inputs).
func isSkin(r, g, b float32) bool {
	R, G, B := r*255, g*255, b*255
	mx, mn := max(R, G, B), min(R, G, B)
	d := R - G
	if d < 0 {
		d = -d
	}
	return R > 95 && G > 40 && B > 20 && mx-mn > 15 && d > 15 && R > G && R > B
}

// skinShare is the share of skin-coloured pixels in the line box grown by
// 30% of its height on every side. Eyes, teeth and mouths of faces the face
// detector missed look like glyph pairs; overlay text rarely sits on skin.
func (f *frame) skinShare(l textLine) float64 {
	pad := int(0.3 * float64(l.y1-l.y0))
	x0, y0 := max(0, l.x0-pad), max(0, l.y0-pad)
	x1, y1 := min(f.w, l.x1+pad), min(f.h, l.y1+pad)
	n, s := 0, 0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			i := y*f.w + x
			n++
			if isSkin(f.r[i], f.g[i], f.b[i]) {
				s++
			}
		}
	}
	if n == 0 {
		return 0
	}
	return float64(s) / float64(n)
}
