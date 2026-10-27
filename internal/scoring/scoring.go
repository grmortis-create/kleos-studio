// Package scoring rates titles, descriptions, tags, thumbnails and links of
// YouTube videos on a 1-10 scale with research-based rules.
//
// Every element score is 1 + 9 * earned / possible over weighted checks
// (model.Check). Checks that do not apply (missing data, Shorts, no channel
// context) are reported as "info" with zero weight so they never move the
// score. The overall video score is the weighted mean of the available
// elements with weights re-normalized. See docs/METHODOLOGY.md.
//
// All functions are pure and fast (live preview on every keystroke).
package scoring

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"kleos/internal/model"
)

// Version of the scoring engine; bump when rules change.
const Version = 1

// Weights of the elements in the overall video score (sum = 1).
type Weights struct {
	Title       float64 `json:"title"`
	Thumbnail   float64 `json:"thumbnail"`
	Description float64 `json:"description"`
	Tags        float64 `json:"tags"`
	Links       float64 `json:"links"`
}

// DefaultWeights are research-based defaults.
func DefaultWeights() Weights {
	return Weights{Title: 0.28, Thumbnail: 0.28, Description: 0.2, Tags: 0.09, Links: 0.15}
}

func (w Weights) zero() bool {
	return w.Title == 0 && w.Thumbnail == 0 && w.Description == 0 && w.Tags == 0 && w.Links == 0
}

// Context carries channel-level information used by video rules.
type Context struct {
	Creator    *model.Creator              // may be nil (preview of a draft)
	Videos     []model.Video               // other videos of the channel (duplicate / boilerplate detection)
	LinkHealth map[string]model.LinkHealth // keyed by URL as written in descriptions
	Weights    Weights
	Now        time.Time

	prep *prepared // channel pre-computation (set by NewContext)
}

// NewContext builds a Context. videos may include the scored video itself;
// rules must skip the video with the same ID. The channel-level work
// (tokenized titles, template lines, palettes ...) is pre-computed once here,
// so scoring one video against a 50-video context takes well under 1 ms.
// If Videos, Creator or LinkHealth are replaced later the cache is detected
// as stale and recomputed per call.
func NewContext(c *model.Creator, videos []model.Video, health map[string]model.LinkHealth, w Weights) *Context {
	ctx := &Context{Creator: c, Videos: videos, LinkHealth: health, Weights: w, Now: time.Now()}
	ctx.prep = prepare(ctx)
	return ctx
}

func ensureCtx(ctx *Context) *Context {
	if ctx == nil {
		return &Context{Weights: DefaultWeights(), Now: time.Now()}
	}
	return ctx
}

func (ctx *Context) now() time.Time {
	if ctx == nil || ctx.Now.IsZero() {
		return time.Now()
	}
	return ctx.Now
}

// ScoreVideo rates all elements of a video and the weighted overall score.
func ScoreVideo(v *model.Video, ctx *Context) model.VideoScores {
	out := model.VideoScores{Version: Version}
	if v == nil {
		out.Band = Band(1)
		return out
	}
	ctx = ensureCtx(ctx)
	p := ctx.prepared()
	a := analyze(v, ctx, p)
	out.Title = scoreTitle(v, ctx, p, a)
	out.Description = scoreDescription(v, ctx, p, a)
	out.Tags = scoreTags(v, ctx, p, a)
	out.Thumbnail = blendReview(scoreThumb(v.Thumb, v, ctx, p), v)
	out.Links = scoreLinks(v, ctx, p, a)

	w := ctx.Weights
	if w.zero() {
		w = DefaultWeights()
	}
	type ew struct {
		e *model.ElementScore
		w float64
	}
	sum, wsum := 0.0, 0.0
	for _, x := range []ew{{&out.Title, w.Title}, {&out.Thumbnail, w.Thumbnail}, {&out.Description, w.Description}, {&out.Tags, w.Tags}, {&out.Links, w.Links}} {
		if x.e.Available && x.w > 0 {
			sum += x.e.Score * x.w
			wsum += x.w
		}
	}
	if wsum > 0 {
		out.Overall = round1(sum / wsum)
	} else {
		out.Overall = 1
	}
	out.Band = Band(out.Overall)
	return out
}

// ScoreTitle rates the title of a video.
func ScoreTitle(v *model.Video, ctx *Context) model.ElementScore {
	if v == nil {
		return unavailable(model.ElTitle, "no video")
	}
	ctx = ensureCtx(ctx)
	p := ctx.prepared()
	return scoreTitle(v, ctx, p, analyze(v, ctx, p))
}

// ScoreDescription rates the description of a video.
func ScoreDescription(v *model.Video, ctx *Context) model.ElementScore {
	if v == nil {
		return unavailable(model.ElDescription, "no video")
	}
	ctx = ensureCtx(ctx)
	p := ctx.prepared()
	return scoreDescription(v, ctx, p, analyze(v, ctx, p))
}

// ScoreTags rates the tags of a video (unavailable when tags are unknown).
func ScoreTags(v *model.Video, ctx *Context) model.ElementScore {
	if v == nil {
		return unavailable(model.ElTags, "no video")
	}
	ctx = ensureCtx(ctx)
	p := ctx.prepared()
	return scoreTags(v, ctx, p, analyze(v, ctx, p))
}

// ScoreThumbnail rates the thumbnail metrics of a video (unavailable when
// v.Thumb is nil).
func ScoreThumbnail(v *model.Video, ctx *Context) model.ElementScore {
	if v == nil {
		return unavailable(model.ElThumbnail, "no video")
	}
	ctx = ensureCtx(ctx)
	return scoreThumb(v.Thumb, v, ctx, ctx.prepared())
}

// ScoreLinks rates the links of a video description.
func ScoreLinks(v *model.Video, ctx *Context) model.ElementScore {
	if v == nil {
		return unavailable(model.ElLinks, "no video")
	}
	ctx = ensureCtx(ctx)
	p := ctx.prepared()
	return scoreLinks(v, ctx, p, analyze(v, ctx, p))
}

// ScoreImage rates a stand-alone image (generated thumbnail) with the thumbnail rules.
func ScoreImage(m *model.ThumbMetrics) model.ElementScore {
	return scoreThumb(m, nil, nil, nil)
}

// Band maps a 1-10 score to good | warning | serious | critical.
func Band(score float64) string {
	switch {
	case score >= 8:
		return model.BandGood
	case score >= 6:
		return model.BandWarning
	case score >= 4:
		return model.BandSerious
	default:
		return model.BandCritical
	}
}

// BandLabel is the human label of a band ("Optimized", "Decent", ...).
func BandLabel(band string) string {
	switch band {
	case model.BandGood:
		return "Optimized"
	case model.BandWarning:
		return "Decent"
	case model.BandSerious:
		return "Needs work"
	default:
		return "Critical"
	}
}

// Grade maps a 1-10 score to A+ .. F.
func Grade(score float64) string {
	switch {
	case score >= 9.5:
		return "A+"
	case score >= 8.5:
		return "A"
	case score >= 7:
		return "B"
	case score >= 5.5:
		return "C"
	case score >= 4:
		return "D"
	default:
		return "F"
	}
}

// ---------------------------------------------------------------------------
// element builder
// ---------------------------------------------------------------------------

type elem struct {
	name   string
	checks []model.Check
}

func newElem(name string) *elem { return &elem{name: name} }

// add records a weighted check. ratio is the share (0-1) of the rule weight
// earned.
func (e *elem) add(id string, ratio float64, status, detail, fix string) {
	r := ruleIndex[id]
	label, impact, weight := id, model.ImpactLow, 5.0
	if r != nil {
		label, impact, weight = r.Label, r.Impact, r.Weight
	}
	ratio = clamp01(ratio)
	if status == model.CheckPass {
		fix = ""
	}
	e.checks = append(e.checks, model.Check{
		ID: id, Label: label, Status: status, Impact: impact, Detail: detail, Fix: fix,
		Points: round2(weight * ratio), Max: weight,
	})
}

// auto picks the status from the ratio: >= 0.85 pass, >= 0.4 warn, else fail.
func (e *elem) auto(id string, ratio float64, detail, fix string) {
	e.add(id, ratio, statusFor(ratio), detail, fix)
}

// info records a check that does not count (not applicable / no data).
func (e *elem) info(id, detail string) {
	r := ruleIndex[id]
	label, impact := id, model.ImpactLow
	if r != nil {
		label, impact = r.Label, r.Impact
	}
	e.checks = append(e.checks, model.Check{ID: id, Label: label, Status: model.CheckInfo, Impact: impact, Detail: detail})
}

func statusFor(r float64) string {
	switch {
	case r >= 0.85:
		return model.CheckPass
	case r >= 0.4:
		return model.CheckWarn
	default:
		return model.CheckFail
	}
}

func impactRank(i string) int {
	switch i {
	case model.ImpactHigh:
		return 3
	case model.ImpactMedium:
		return 2
	default:
		return 1
	}
}

func (e *elem) result(unavailableReason string) model.ElementScore {
	earned, possible := 0.0, 0.0
	for _, c := range e.checks {
		earned += c.Points
		possible += c.Max
	}
	if possible <= 0 {
		es := unavailable(e.name, unavailableReason)
		es.Checks = e.checks
		return es
	}
	score := calibrate(earned/possible, e.checks)
	es := model.ElementScore{
		Element: e.name, Score: score, Available: true,
		Grade: Grade(score), Band: Band(score), Checks: e.checks,
	}
	es.Summary = summarize(es)
	return es
}

func unavailable(el, reason string) model.ElementScore {
	if reason == "" {
		reason = "no data"
	}
	return model.ElementScore{Element: el, Score: 0, Available: false, Grade: "", Band: "", Summary: "Not rated: " + reason, Checks: []model.Check{}}
}

func summarize(es model.ElementScore) string {
	var worst *model.Check
	for i := range es.Checks {
		c := &es.Checks[i]
		if c.Status != model.CheckFail && c.Status != model.CheckWarn {
			continue
		}
		if worst == nil || worse(c, worst) {
			worst = c
		}
	}
	head := BandLabel(es.Band)
	if worst == nil {
		return head + ": all checks pass"
	}
	s := head + ": " + worst.Label
	if worst.Detail != "" {
		s += " - " + worst.Detail
	}
	return s
}

func worse(a, b *model.Check) bool {
	sa, sb := statusRank(a.Status), statusRank(b.Status)
	if sa != sb {
		return sa > sb
	}
	la, lb := a.Max-a.Points, b.Max-b.Points
	if la != lb {
		return la > lb
	}
	return impactRank(a.Impact) > impactRank(b.Impact)
}

func statusRank(s string) int {
	switch s {
	case model.CheckFail:
		return 2
	case model.CheckWarn:
		return 1
	}
	return 0
}

// ---------------------------------------------------------------------------
// numeric helpers
// ---------------------------------------------------------------------------

func round1(x float64) float64 { return math.Round(x*10) / 10 }
func round2(x float64) float64 { return math.Round(x*100) / 100 }

func clamp01(x float64) float64 {
	switch {
	case math.IsNaN(x):
		return 0
	case x < 0:
		return 0
	case x > 1:
		return 1
	}
	return x
}

// lerp maps x in [x0, x1] to [y0, y1] (clamped).
func lerp(x, x0, x1, y0, y1 float64) float64 {
	if x1 == x0 {
		return y1
	}
	t := (x - x0) / (x1 - x0)
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	return y0 + t*(y1-y0)
}

func quoteList(xs []string, max int) string {
	if len(xs) > max {
		xs = append(append([]string(nil), xs[:max]...), "...")
	}
	q := make([]string, len(xs))
	for i, x := range xs {
		if x == "..." {
			q[i] = x
		} else {
			q[i] = "'" + x + "'"
		}
	}
	return strings.Join(q, ", ")
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// calibrate turns the earned share of points into a 1-10 score.
//
// A plain linear scale is too generous: many checks reward the absence of a
// mistake (no emoji spam, no ALL CAPS), so even a weak element collects most
// points. The curve 1 + 9 * r^1.5 keeps excellent work near 10 (r = 0.95 gives
// 9.3) but separates the middle (r = 0.8 gives 7.4, r = 0.6 gives 5.2).
// Gates: a failing high-impact check caps the element at 6.9 (it cannot be
// "Optimized"), two or more cap it at 4.9 ("Needs work").
func calibrate(r float64, checks []model.Check) float64 {
	if r < 0 {
		r = 0
	}
	if r > 1 {
		r = 1
	}
	score := 1 + 9*math.Pow(r, 1.5)
	highFails := 0
	for _, c := range checks {
		if c.Status == model.CheckFail && c.Impact == model.ImpactHigh {
			highFails++
		}
	}
	switch {
	case highFails >= 2 && score > 4.9:
		score = 4.9
	case highFails == 1 && score > 6.9:
		score = 6.9
	}
	return round1(score)
}

// ReviewShare is the share of the AI vision review in the thumbnail score when
// a current review exists (0.5 = half measured metrics, half AI checklist).
var ReviewShare = 0.5

// blendReview mixes the AI vision review into the thumbnail score. Pixel
// metrics cannot see emotion, story or whether the words are readable; the
// review checklist can. The review only counts while it matches the image.
func blendReview(es model.ElementScore, v *model.Video) model.ElementScore {
	if !es.Available || v == nil || v.ThumbReview == nil || v.Thumb == nil || v.ThumbReview.Score <= 0 || ReviewShare <= 0 {
		return es
	}
	r := v.ThumbReview
	if HammingHex(r.Hash, v.Thumb.DHash) > 6 {
		es.Checks = append(es.Checks, model.Check{ID: "thumbnail.ai_review", Label: "AI vision review", Status: model.CheckInfo,
			Impact: model.ImpactHigh, Detail: "The thumbnail changed after the last AI review - run the review again"})
		return es
	}
	metric := es.Score
	es.Score = round1((1-ReviewShare)*metric + ReviewShare*r.Score)
	st := model.CheckPass
	switch {
	case r.Score < 4:
		st = model.CheckFail
	case r.Score < 7:
		st = model.CheckWarn
	}
	fix := ""
	if len(r.Problems) > 0 {
		fix = r.Problems[0]
		if len(r.Problems) > 1 {
			fix += " " + r.Problems[1]
		}
	}
	detail := fmt.Sprintf("AI review %.1f/10 (measured metrics %.1f): %s", r.Score, metric, r.Verdict)
	es.Checks = append(es.Checks, model.Check{ID: "thumbnail.ai_review", Label: "AI vision review", Status: st,
		Impact: model.ImpactHigh, Detail: detail, Fix: fix})
	for _, it := range r.Checklist {
		if it.Score <= 2 {
			es.Checks = append(es.Checks, model.Check{ID: "thumbnail.ai_" + it.Key, Label: it.Label + " (AI)", Status: model.CheckWarn,
				Impact: model.ImpactMedium, Detail: fmt.Sprintf("%.0f/5 - %s", it.Score, it.Note), Fix: it.Note})
		}
	}
	es.Grade, es.Band = Grade(es.Score), Band(es.Score)
	es.Summary = summarize(es)
	return es
}
