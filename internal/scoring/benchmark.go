package scoring

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"sync/atomic"
	"time"

	"kleos/internal/model"
)

// Thumbnail benchmark: percentile distributions of the thumbnail metrics
// over the newest long-form uploads of top creators, in two groups
// (international packaging leaders and the biggest Greek creators).
//
// The default benchmark is embedded (benchmark_default.json, built with
// internal/benchmark from real channels, see docs/METHODOLOGY.md). A
// rebuilt one can replace it at run time with SetBenchmark. The thumbnail
// rules read it for the text-size, face-size and colour bands and for the
// "compared with top creators" info check; CompareThumb powers the
// benchmark API.

// Benchmark group ids.
const (
	BenchGlobal = "global_top"
	BenchGreek  = "greek_top"
)

// BenchmarkVersion is the format version of Benchmark.
const BenchmarkVersion = 1

// BenchDist is the distribution of one metric over a benchmark group.
type BenchDist struct {
	N   int     `json:"n"` // thumbnails the distribution covers
	P10 float64 `json:"p10"`
	P25 float64 `json:"p25"`
	P50 float64 `json:"p50"`
	P75 float64 `json:"p75"`
	P90 float64 `json:"p90"`
	// Q holds 21 quantiles (p0, p5, ..., p100) for percentile lookup.
	Q []float64 `json:"q"`
}

// BenchChannel is one source channel of a benchmark group.
type BenchChannel struct {
	Input       string  `json:"input"` // handle or id as configured
	ChannelID   string  `json:"channelId"`
	Title       string  `json:"title"`
	Subscribers int64   `json:"subscribers"`
	Thumbs      int     `json:"thumbs"`               // thumbnails analysed
	TextShare   float64 `json:"textShare"`            // share of thumbnails with text
	FaceShare   float64 `json:"faceShare"`            // share of thumbnails with a face
	TextHeight  float64 `json:"textHeight,omitempty"` // median tallest-line height of thumbnails with text
	FaceArea    float64 `json:"faceArea,omitempty"`   // median largest-face area of thumbnails with a face
	Error       string  `json:"error,omitempty"`      // why the channel could not be read
}

// BenchGroup is one benchmark group (e.g. global_top).
type BenchGroup struct {
	Label    string               `json:"label"`
	Channels []BenchChannel       `json:"channels"`
	Thumbs   int                  `json:"thumbs"`
	Shares   map[string]float64   `json:"shares"`  // withText, withFace (0-1)
	Metrics  map[string]BenchDist `json:"metrics"` // keyed by BenchMetric.Key
}

// Benchmark is a set of benchmark groups.
type Benchmark struct {
	Version    int                    `json:"version"`
	BuiltAt    time.Time              `json:"builtAt"`
	PerChannel int                    `json:"perChannel"` // newest long-form uploads read per channel
	Note       string                 `json:"note,omitempty"`
	Groups     map[string]*BenchGroup `json:"groups"`
}

// Group returns a group or nil.
func (b *Benchmark) Group(id string) *BenchGroup {
	if b == nil || b.Groups == nil {
		return nil
	}
	return b.Groups[id]
}

// Dist returns the distribution of a metric in a group (ok=false when missing).
func (b *Benchmark) Dist(group, key string) (BenchDist, bool) {
	g := b.Group(group)
	if g == nil {
		return BenchDist{}, false
	}
	d, ok := g.Metrics[key]
	return d, ok && d.N > 0 && len(d.Q) == 21
}

// Validate checks that a benchmark is usable.
func (b *Benchmark) Validate() error {
	if b == nil {
		return errors.New("scoring: nil benchmark")
	}
	if len(b.Groups) == 0 {
		return errors.New("scoring: benchmark has no groups")
	}
	for id, g := range b.Groups {
		if g == nil || len(g.Metrics) == 0 {
			return fmt.Errorf("scoring: benchmark group %q has no metrics", id)
		}
		for k, d := range g.Metrics {
			if d.N > 0 && len(d.Q) != 21 {
				return fmt.Errorf("scoring: benchmark %s/%s has %d quantiles, want 21", id, k, len(d.Q))
			}
			for i := 1; i < len(d.Q); i++ {
				if d.Q[i] < d.Q[i-1] || math.IsNaN(d.Q[i]) {
					return fmt.Errorf("scoring: benchmark %s/%s quantiles not sorted", id, k)
				}
			}
		}
	}
	return nil
}

// ParseBenchmark decodes and validates a benchmark JSON.
func ParseBenchmark(data []byte) (*Benchmark, error) {
	var b Benchmark
	if err := json.Unmarshal(data, &b); err != nil {
		return nil, fmt.Errorf("scoring: decode benchmark: %w", err)
	}
	if err := b.Validate(); err != nil {
		return nil, err
	}
	return &b, nil
}

//go:embed benchmark_default.json
var defaultBenchmarkJSON []byte

var (
	defaultBench = func() *Benchmark {
		b, err := ParseBenchmark(defaultBenchmarkJSON)
		if err != nil {
			return &Benchmark{Version: BenchmarkVersion, Groups: map[string]*BenchGroup{}}
		}
		return b
	}()
	activeBench atomic.Pointer[Benchmark]
)

// DefaultBenchmark returns the embedded benchmark (do not modify it).
func DefaultBenchmark() *Benchmark { return defaultBench }

// CurrentBenchmark returns the benchmark the rules use (never nil).
func CurrentBenchmark() *Benchmark {
	if b := activeBench.Load(); b != nil {
		return b
	}
	return defaultBench
}

// SetBenchmark replaces the benchmark the rules use; nil restores the
// embedded default. An invalid benchmark is rejected. Safe for concurrent use.
func SetBenchmark(b *Benchmark) error {
	if b == nil {
		activeBench.Store(nil)
		return nil
	}
	if err := b.Validate(); err != nil {
		return err
	}
	activeBench.Store(b)
	return nil
}

// Quantiles returns the 21 quantiles (p0, p5, ..., p100) of values
// (linear interpolation between order statistics); nil when empty.
func Quantiles(values []float64) []float64 {
	var v []float64
	for _, x := range values {
		if !math.IsNaN(x) && !math.IsInf(x, 0) {
			v = append(v, x)
		}
	}
	if len(v) == 0 {
		return nil
	}
	sort.Float64s(v)
	q := make([]float64, 21)
	for i := range q {
		pos := float64(i) / 20 * float64(len(v)-1)
		lo := int(math.Floor(pos))
		hi := min(lo+1, len(v)-1)
		q[i] = round4(v[lo] + (pos-float64(lo))*(v[hi]-v[lo]))
	}
	return q
}

// NewBenchDist builds a distribution from raw values.
func NewBenchDist(values []float64) BenchDist {
	q := Quantiles(values)
	if q == nil {
		return BenchDist{}
	}
	return BenchDist{N: len(values), P10: q[2], P25: q[5], P50: q[10], P75: q[15], P90: q[18], Q: q}
}

// Percentile is the share (0-100) of the group at or below v, linearly
// interpolated between the stored quantiles; ties take the middle of the
// tied range. -1 when the distribution is empty.
func (d BenchDist) Percentile(v float64) float64 {
	q := d.Q
	if len(q) != 21 || math.IsNaN(v) {
		return -1
	}
	if v < q[0] {
		return 0
	}
	if v > q[20] {
		return 100
	}
	first, last := -1, -1
	for i, x := range q {
		if x == v {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	if first >= 0 {
		return math.Round(5 * float64(first+last) / 2)
	}
	for i := 1; i < 21; i++ {
		if v < q[i] {
			return math.Round(5*float64(i-1) + 5*(v-q[i-1])/(q[i]-q[i-1]))
		}
	}
	return 100
}

func round4(x float64) float64 { return math.Round(x*1e4) / 1e4 }

// ---------------------------------------------------------------------------
// metrics
// ---------------------------------------------------------------------------

// Directions of a benchmark metric.
const (
	BetterHigher = "higher" // more is better (contrast, text size ...)
	BetterLower  = "lower"  // less is better (clutter, text lines)
	BetterBand   = "band"   // the typical middle is best (brightness ...)
)

// Populations a benchmark metric covers.
const (
	OfAll  = "all"  // every thumbnail
	OfText = "text" // thumbnails with detected text
	OfFace = "face" // thumbnails with a detected face
)

// BenchMetric defines one benchmarked thumbnail metric.
type BenchMetric struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Plain  string `json:"plain"`  // plain-language meaning
	Unit   string `json:"unit"`   // "%" (0-1 shown as percent) | "" (number)
	Better string `json:"better"` // higher | lower | band
	Of     string `json:"of"`     // all | text | face
	// Value extracts the metric; ok=false when the thumbnail is outside
	// the population (e.g. no text for textHeight).
	Value func(m *model.ThumbMetrics) (float64, bool) `json:"-"`
}

// BenchMetrics are the benchmarked metrics, in display order. The builder
// (internal/benchmark) and the comparisons use the same extractors.
var BenchMetrics = []BenchMetric{
	{Key: "textHeight", Label: "Text size", Plain: "Height of the biggest text line as a share of the thumbnail height. Bigger reads on a phone.", Unit: "%", Better: BetterHigher, Of: OfText,
		Value: func(m *model.ThumbMetrics) (float64, bool) { h := TextHeightOf(m); return h, h > 0 }},
	{Key: "textLines", Label: "Text lines", Plain: "Number of text lines. Top creators use one or two.", Better: BetterLower, Of: OfText,
		Value: func(m *model.ThumbMetrics) (float64, bool) { n := TextRowsOf(m); return float64(n), n > 0 }},
	{Key: "textWords", Label: "Text words", Plain: "Estimated number of words on the image (from the text line sizes, no OCR).", Better: BetterLower, Of: OfText,
		Value: func(m *model.ThumbMetrics) (float64, bool) { n := TextWordsOf(m); return float64(n), n > 0 }},
	{Key: "textCoverage", Label: "Text area", Plain: "Share of the image covered by text.", Unit: "%", Better: BetterBand, Of: OfText,
		Value: func(m *model.ThumbMetrics) (float64, bool) { return m.TextCoverage, HasText(m) }},
	{Key: "faceArea", Label: "Face size", Plain: "Size of the largest face as a share of the frame. Close-ups read better small.", Unit: "%", Better: BetterHigher, Of: OfFace,
		Value: func(m *model.ThumbMetrics) (float64, bool) { return m.FaceArea, m.FaceCount > 0 }},
	{Key: "faceCount", Label: "Faces", Plain: "Number of faces detected.", Better: BetterBand, Of: OfAll,
		Value: func(m *model.ThumbMetrics) (float64, bool) { return float64(m.FaceCount), true }},
	{Key: "contrast", Label: "Contrast", Plain: "Separation of light and dark areas.", Better: BetterHigher, Of: OfAll,
		Value: func(m *model.ThumbMetrics) (float64, bool) { return m.Contrast, true }},
	{Key: "mobileContrast", Label: "Contrast on phones", Plain: "Contrast after shrinking to 168x94 px.", Better: BetterHigher, Of: OfAll,
		Value: func(m *model.ThumbMetrics) (float64, bool) { return m.MobileContrast, m.MobileContrast > 0 }},
	{Key: "colorfulness", Label: "Colourfulness", Plain: "How vivid the colours are (Hasler-Suesstrunk).", Better: BetterHigher, Of: OfAll,
		Value: func(m *model.ThumbMetrics) (float64, bool) { return m.Colorfulness, true }},
	{Key: "saturation", Label: "Saturation", Plain: "Colour intensity.", Unit: "%", Better: BetterBand, Of: OfAll,
		Value: func(m *model.ThumbMetrics) (float64, bool) { return m.Saturation, true }},
	{Key: "brightness", Label: "Brightness", Plain: "How light the image is.", Unit: "%", Better: BetterBand, Of: OfAll,
		Value: func(m *model.ThumbMetrics) (float64, bool) { return m.Brightness, true }},
	{Key: "sharpness", Label: "Sharpness", Plain: "How crisp the details are.", Better: BetterHigher, Of: OfAll,
		Value: func(m *model.ThumbMetrics) (float64, bool) { return m.Sharpness, m.Sharpness > 0 || m.EdgeDensity > 0 }},
	{Key: "clutter", Label: "Clutter", Plain: "Visual busyness. Lower reads faster.", Better: BetterLower, Of: OfAll,
		Value: func(m *model.ThumbMetrics) (float64, bool) { return m.Clutter, true }},
	{Key: "subjectFocus", Label: "Subject focus", Plain: "How clearly one subject dominates.", Better: BetterHigher, Of: OfAll,
		Value: func(m *model.ThumbMetrics) (float64, bool) { return m.SubjectFocus, true }},
}

// BenchMetricByKey returns a metric definition.
func BenchMetricByKey(key string) (BenchMetric, bool) {
	for _, m := range BenchMetrics {
		if m.Key == key {
			return m, true
		}
	}
	return BenchMetric{}, false
}

// Benchmark shares (BenchGroup.Shares keys).
const (
	ShareWithText = "withText"
	ShareWithFace = "withFace"
)

// ---------------------------------------------------------------------------
// text / face layout helpers (work on older analyses too)
// ---------------------------------------------------------------------------

// textBoxPad is the padding the analyzer adds around a text line, as a
// share of the line height on each side (analysis.textPadFrac).
const textBoxPad = 0.08

// HasText reports whether text was detected on the thumbnail.
func HasText(m *model.ThumbMetrics) bool {
	return m != nil && (m.TextLines > 0 || len(m.TextBoxes) > 0 || m.TextHeight > 0)
}

// TextHeightOf is the tallest text line / image height. Analyses made
// before TextHeight existed derive it from the padded text boxes.
func TextHeightOf(m *model.ThumbMetrics) float64 {
	if m == nil {
		return 0
	}
	if m.TextHeight > 0 {
		return m.TextHeight
	}
	h := 0.0
	for _, b := range m.TextBoxes {
		h = math.Max(h, b.H/(1+2*textBoxPad))
	}
	return round4(h)
}

// TextRowsOf is the number of text rows (derived from the boxes for older
// analyses: boxes that share most of their vertical extent are one row).
func TextRowsOf(m *model.ThumbMetrics) int {
	if m == nil {
		return 0
	}
	if m.TextLines > 0 {
		return m.TextLines
	}
	bs := m.TextBoxes
	rows := 0
	used := make([]bool, len(bs))
	for i := range bs {
		if used[i] {
			continue
		}
		rows++
		used[i] = true
		for j := i + 1; j < len(bs); j++ {
			if used[j] {
				continue
			}
			ov := math.Min(bs[i].Y+bs[i].H, bs[j].Y+bs[j].H) - math.Max(bs[i].Y, bs[j].Y)
			if ov >= 0.5*math.Min(bs[i].H, bs[j].H) {
				used[j] = true
			}
		}
	}
	return rows
}

// TextCenterOf is the area-weighted centroid of the text boxes.
func TextCenterOf(m *model.ThumbMetrics) (x, y float64, ok bool) {
	if m == nil {
		return 0, 0, false
	}
	if m.TextCenterX > 0 || m.TextCenterY > 0 {
		return m.TextCenterX, m.TextCenterY, true
	}
	var ax, ay, at float64
	for _, b := range m.TextBoxes {
		a := b.W * b.H
		ax += a * (b.X + b.W/2)
		ay += a * (b.Y + b.H/2)
		at += a
	}
	if at <= 0 {
		return 0, 0, false
	}
	return ax / at, ay / at, true
}

// largestFace returns the largest face box.
func largestFace(m *model.ThumbMetrics) (model.Box, bool) {
	if m == nil || len(m.Faces) == 0 {
		return model.Box{}, false
	}
	best := m.Faces[0]
	for _, f := range m.Faces[1:] {
		if f.W*f.H > best.W*best.H {
			best = f
		}
	}
	return best, true
}

// ---------------------------------------------------------------------------
// comparisons
// ---------------------------------------------------------------------------

// BenchPosition is where a value sits in one benchmark group.
type BenchPosition struct {
	Group      string  `json:"group"`
	Label      string  `json:"label"`
	Percentile float64 `json:"percentile"` // 0-100; -1 when not comparable
	N          int     `json:"n"`
	P10        float64 `json:"p10"`
	P25        float64 `json:"p25"`
	P50        float64 `json:"p50"`
	P75        float64 `json:"p75"`
	P90        float64 `json:"p90"`
}

// BenchComparison compares one metric of a thumbnail with the benchmark.
type BenchComparison struct {
	Key    string          `json:"key"`
	Label  string          `json:"label"`
	Plain  string          `json:"plain"`
	Unit   string          `json:"unit"`
	Better string          `json:"better"`
	Of     string          `json:"of"`
	Has    bool            `json:"has"` // the thumbnail is in the metric's population
	Value  float64         `json:"value"`
	Groups []BenchPosition `json:"groups"`
	// Verdict against global_top (greek_top when global is missing):
	// good | typical | weak | poor | unusual | n/a.
	Verdict string `json:"verdict"`
}

// BenchShare compares a yes/no property (text / face present) with the groups.
type BenchShare struct {
	Key    string             `json:"key"`
	Label  string             `json:"label"`
	Has    bool               `json:"has"`
	Groups map[string]float64 `json:"groups"` // share of the group's thumbnails with the property
}

// BenchGroupInfo describes a group in a report.
type BenchGroupInfo struct {
	ID       string   `json:"id"`
	Label    string   `json:"label"`
	Thumbs   int      `json:"thumbs"`
	Channels []string `json:"channels"`
}

// BenchReport is the comparison of a thumbnail with the current benchmark.
type BenchReport struct {
	BuiltAt time.Time         `json:"builtAt"`
	Groups  []BenchGroupInfo  `json:"groups"`
	Metrics []BenchComparison `json:"metrics"`
	Shares  []BenchShare      `json:"shares"`
}

// benchGroupOrder is the display order of the groups.
var benchGroupOrder = []string{BenchGlobal, BenchGreek}

func (b *Benchmark) groupIDs() []string {
	var ids []string
	seen := map[string]bool{}
	for _, id := range benchGroupOrder {
		if b.Group(id) != nil {
			ids = append(ids, id)
			seen[id] = true
		}
	}
	var rest []string
	for id := range b.Groups {
		if !seen[id] && b.Groups[id] != nil {
			rest = append(rest, id)
		}
	}
	sort.Strings(rest)
	return append(ids, rest...)
}

// CompareThumb compares thumbnail metrics with the current benchmark.
func CompareThumb(m *model.ThumbMetrics) BenchReport {
	return CurrentBenchmark().Compare(m)
}

// Compare compares thumbnail metrics with this benchmark.
func (b *Benchmark) Compare(m *model.ThumbMetrics) BenchReport {
	rep := BenchReport{Groups: []BenchGroupInfo{}, Metrics: []BenchComparison{}, Shares: []BenchShare{}}
	if b == nil {
		return rep
	}
	rep.BuiltAt = b.BuiltAt
	ids := b.groupIDs()
	for _, id := range ids {
		g := b.Groups[id]
		info := BenchGroupInfo{ID: id, Label: g.Label, Thumbs: g.Thumbs, Channels: []string{}}
		for _, c := range g.Channels {
			if c.Thumbs > 0 {
				name := c.Title
				if name == "" {
					name = c.Input
				}
				info.Channels = append(info.Channels, name)
			}
		}
		rep.Groups = append(rep.Groups, info)
	}
	missing := m == nil // no metrics: the distributions are still reported
	if missing {
		m = &model.ThumbMetrics{}
	}
	for _, def := range BenchMetrics {
		v, has := def.Value(m)
		has = has && !missing
		c := BenchComparison{Key: def.Key, Label: def.Label, Plain: def.Plain, Unit: def.Unit, Better: def.Better, Of: def.Of,
			Has: has, Value: round4(v), Groups: []BenchPosition{}, Verdict: "n/a"}
		for _, id := range ids {
			d, ok := b.Dist(id, def.Key)
			if !ok {
				continue
			}
			pos := BenchPosition{Group: id, Label: b.Groups[id].Label, Percentile: -1, N: d.N,
				P10: d.P10, P25: d.P25, P50: d.P50, P75: d.P75, P90: d.P90}
			if has {
				pos.Percentile = d.Percentile(v)
			}
			c.Groups = append(c.Groups, pos)
		}
		if has && len(c.Groups) > 0 {
			c.Verdict = verdict(def.Better, c.Groups[0].Percentile)
		}
		rep.Metrics = append(rep.Metrics, c)
	}
	for _, sh := range []struct {
		key, label string
		has        bool
	}{{ShareWithText, "Uses text", !missing && HasText(m)}, {ShareWithFace, "Shows a face", !missing && m.FaceCount > 0}} {
		s := BenchShare{Key: sh.key, Label: sh.label, Has: sh.has, Groups: map[string]float64{}}
		for _, id := range ids {
			if v, ok := b.Groups[id].Shares[sh.key]; ok {
				s.Groups[id] = v
			}
		}
		rep.Shares = append(rep.Shares, s)
	}
	return rep
}

// verdict classifies a percentile for a direction.
func verdict(better string, pct float64) string {
	if pct < 0 {
		return "n/a"
	}
	switch better {
	case BetterLower:
		pct = 100 - pct
		fallthrough
	case BetterHigher:
		switch {
		case pct >= 50:
			return "good"
		case pct >= 25:
			return "typical"
		case pct >= 10:
			return "weak"
		default:
			return "poor"
		}
	default:
		if pct >= 10 && pct <= 90 {
			return "typical"
		}
		return "unusual"
	}
}

// benchPct returns the percentile of a metric value in a group (-1 = n/a).
func benchPct(group, key string, v float64) float64 {
	d, ok := CurrentBenchmark().Dist(group, key)
	if !ok {
		return -1
	}
	return d.Percentile(v)
}

// benchQ returns quantile p (0-100, multiple of 5) of a metric in the
// global group (greek when missing) or def when there is no benchmark.
func benchQ(key string, p int, def float64) float64 {
	b := CurrentBenchmark()
	for _, g := range []string{BenchGlobal, BenchGreek} {
		if d, ok := b.Dist(g, key); ok && d.N >= 30 {
			return d.Q[min(20, max(0, p/5))]
		}
	}
	return def
}
