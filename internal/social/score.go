package social

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"kleos/internal/model"
	"kleos/internal/scoring"
)

// Context is what the rubric knows beyond the account itself.
type Context struct {
	Creator *model.Creator      // the ViewForge creator (YouTube channel); may be nil
	Topics  []string            // topic keywords: YouTube channel keywords, category, top title terms
	Others  map[string]*Account // the creator's accounts on the other platforms
	Now     time.Time
}

func (c *Context) now() time.Time {
	if c == nil || c.Now.IsZero() {
		return time.Now()
	}
	return c.Now
}

// topics: the creator's topics, completed with the account's own topical
// hashtags when fewer than 3 are known.
func (c *Context) topics(posts []Post) []string {
	var out []string
	seen := map[string]bool{}
	add := func(t string) {
		t = strings.TrimSpace(t)
		k := fold(t)
		if len([]rune(k)) < 3 || seen[k] {
			return
		}
		seen[k] = true
		out = append(out, t)
	}
	if c != nil {
		for _, t := range c.Topics {
			add(t)
		}
	}
	if len(out) < 3 {
		for _, t := range TopicsFromPosts(posts, 8) {
			add(t)
		}
	}
	return out
}

// RecentPosts is how many of the latest posts make the account's caption,
// hashtag and format scores.
const RecentPosts = 24

// freshAge: posts younger than this are left out of engagement (their counts
// are still growing).
const freshAge = 72 * time.Hour

// PostScore is the rating of one post.
type PostScore struct {
	Overall  float64            `json:"overall"`
	Band     string             `json:"band"`
	Caption  model.ElementScore `json:"caption"`
	Hashtags model.ElementScore `json:"hashtags"`
	Format   model.ElementScore `json:"format"`
}

// Fix is a failed or warning rule with what to do and why.
type Fix struct {
	RuleID  string         `json:"ruleId"`
	Element string         `json:"element"`
	Label   string         `json:"label"`
	Impact  string         `json:"impact"`
	Status  string         `json:"status"`
	Detail  string         `json:"detail,omitempty"`
	Fix     string         `json:"fix"`
	Lost    float64        `json:"lost"`            // points lost inside the element
	Posts   int            `json:"posts,omitempty"` // posts failing / warning (post rules)
	Of      int            `json:"of,omitempty"`    // posts evaluated
	Sources []model.Source `json:"sources"`
}

// Report is the full rating of one account.
type Report struct {
	Platform    string               `json:"platform"`
	Overall     float64              `json:"overall"`
	Band        string               `json:"band"`
	Grade       string               `json:"grade"`
	Elements    []model.ElementScore `json:"elements"`
	Fixes       []Fix                `json:"fixes"`
	Posts       map[string]PostScore `json:"posts"`
	PostsScored int                  `json:"postsScored"` // posts behind the caption / hashtag / format scores
	Topics      []string             `json:"topics"`      // keywords the rubric looked for
	Version     int                  `json:"version"`
}

// Score rates an account and its posts.
func Score(acc *Account, posts []Post, ctx *Context) Report {
	if ctx == nil {
		ctx = &Context{}
	}
	rep := Report{Platform: acc.Platform, Version: Version, Posts: map[string]PostScore{}, Elements: []model.ElementScore{}, Fixes: []Fix{}}
	sorted := sortedPosts(posts)
	topics := ctx.topics(sorted)
	rep.Topics = append([]string{}, topics...)
	var caps, tags, fmts []model.ElementScore
	n := 0
	for i := range sorted {
		p := &sorted[i]
		ps := ScorePost(acc, p, ctx, topics)
		rep.Posts[p.ID] = ps
		if p.Kind == KindStory || n >= RecentPosts {
			continue
		}
		n++
		caps, tags, fmts = append(caps, ps.Caption), append(tags, ps.Hashtags), append(fmts, ps.Format)
	}
	rep.PostsScored = n
	noPosts := "no posts yet"
	rep.Elements = []model.ElementScore{
		scoreProfile(acc, ctx, topics),
		ScoreBio(acc, ctx, topics),
		scoreLinks(acc, ctx),
		aggregate(ElCaption, caps, noPosts),
		aggregate(ElHashtags, tags, noPosts),
		aggregate(ElFormat, fmts, "no post with a known duration or size"),
		scoreCadence(acc, sorted, ctx),
		scoreEngagement(acc, sorted, ctx),
		scoreConsistency(acc, ctx),
	}
	sum, wsum := 0.0, 0.0
	for _, e := range rep.Elements {
		if w := Weights[e.Element]; e.Available && w > 0 {
			sum += e.Score * w
			wsum += w
		}
	}
	rep.Overall = 1
	if wsum > 0 {
		rep.Overall = round1(sum / wsum)
	}
	rep.Band, rep.Grade = scoring.Band(rep.Overall), scoring.Grade(rep.Overall)
	rep.Fixes = fixes(rep.Elements)
	return rep
}

// sortedPosts returns the posts newest first.
func sortedPosts(posts []Post) []Post {
	out := append([]Post(nil), posts...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].PostedAt.After(out[j].PostedAt) })
	return out
}

// Post element weights in a post's overall score.
var postWeights = map[string]float64{ElCaption: 0.45, ElHashtags: 0.2, ElFormat: 0.35}

// ScorePost rates the caption, hashtags and format of one post.
func ScorePost(acc *Account, p *Post, ctx *Context, topics []string) PostScore {
	ps := PostScore{}
	ps.Caption, ps.Hashtags = ScoreCaption(acc, p, ctx, topics)
	ps.Format = scoreFormat(acc, p)
	sum, wsum := 0.0, 0.0
	for _, e := range []model.ElementScore{ps.Caption, ps.Hashtags, ps.Format} {
		if e.Available {
			sum += e.Score * postWeights[e.Element]
			wsum += postWeights[e.Element]
		}
	}
	if wsum > 0 {
		ps.Overall = round1(sum / wsum)
		ps.Band = scoring.Band(ps.Overall)
	}
	return ps
}

// ---------------------------------------------------------------------------
// element builder (same scale as internal/scoring)
// ---------------------------------------------------------------------------

type elem struct {
	name   string
	checks []model.Check
}

func newElem(name string) *elem { return &elem{name: name, checks: []model.Check{}} }

// add records a weighted check; ratio is the share (0-1) of the rule weight
// earned. fix "" uses the rule's generic fix.
func (e *elem) add(id string, ratio float64, status, detail, fix string) {
	r := ruleIndex[id]
	label, impact, weight := id, low, 5.0
	if r != nil {
		label, impact, weight = r.Label, r.Impact, r.Weight
		if fix == "" {
			fix = r.Fix
		}
	}
	ratio = clamp01(ratio)
	if status == model.CheckPass {
		fix = ""
	}
	e.checks = append(e.checks, model.Check{ID: id, Label: label, Status: status, Impact: impact, Detail: detail, Fix: fix,
		Points: round2(weight * ratio), Max: weight})
}

// auto picks the status from the ratio: >= 0.85 pass, >= 0.4 warn, else fail.
func (e *elem) auto(id string, ratio float64, detail, fix string) {
	e.add(id, ratio, statusFor(ratio), detail, fix)
}

// info records a check that does not count (not applicable / no data).
func (e *elem) info(id, detail string) {
	r := ruleIndex[id]
	label, impact := id, low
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
	es := model.ElementScore{Element: e.name, Score: score, Available: true, Grade: scoring.Grade(score), Band: scoring.Band(score), Checks: e.checks}
	es.Summary = summarize(es)
	return es
}

func unavailable(el, reason string) model.ElementScore {
	if reason == "" {
		reason = "no data"
	}
	return model.ElementScore{Element: el, Available: false, Summary: "Not rated: " + reason, Checks: []model.Check{}}
}

// calibrate is the YouTube rubric's curve: 1 + 9·r^1.5, capped at 6.9 with
// one failed high-impact rule and at 4.9 with two or more.
func calibrate(r float64, checks []model.Check) float64 {
	score := 1 + 9*math.Pow(clamp01(r), 1.5)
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
	head := scoring.BandLabel(es.Band)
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
	if la, lb := a.Max-a.Points, b.Max-b.Points; la != lb {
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

func impactRank(i string) int {
	switch i {
	case model.ImpactHigh:
		return 3
	case model.ImpactMedium:
		return 2
	}
	return 1
}

// aggregate averages per-post element scores; each rule becomes one check
// with the mean points and how many posts fail or warn.
func aggregate(name string, scores []model.ElementScore, reason string) model.ElementScore {
	var avail []model.ElementScore
	for _, s := range scores {
		if s.Available {
			avail = append(avail, s)
		}
	}
	if len(avail) == 0 {
		es := unavailable(name, reason)
		for _, s := range scores {
			if len(s.Checks) > 0 {
				es.Summary = s.Summary
				es.Checks = s.Checks
				break
			}
		}
		return es
	}
	type agg struct {
		check       model.Check
		n, bad, mid int
		points      float64
		infoDetail  string
		example     string // detail of the first failing / warning post
	}
	var order []string
	byID := map[string]*agg{}
	sum := 0.0
	for _, s := range avail {
		sum += s.Score
		for _, c := range s.Checks {
			a := byID[c.ID]
			if a == nil {
				a = &agg{check: c}
				byID[c.ID] = a
				order = append(order, c.ID)
			}
			if c.Status == model.CheckInfo {
				if a.infoDetail == "" {
					a.infoDetail = c.Detail
				}
				continue
			}
			a.n++
			a.points += c.Points
			a.check.Max = c.Max
			switch c.Status {
			case model.CheckFail:
				a.bad++
			case model.CheckWarn:
				a.mid++
			}
			if (c.Status == model.CheckFail || c.Status == model.CheckWarn) && a.example == "" {
				a.example = c.Detail
			}
		}
	}
	e := newElem(name)
	for _, id := range order {
		a := byID[id]
		if a.n == 0 {
			e.info(id, a.infoDetail)
			continue
		}
		ratio := a.points / float64(a.n) / a.check.Max
		detail := fmt.Sprintf("passes on all %d posts", a.n)
		if a.bad+a.mid > 0 {
			detail = fmt.Sprintf("%d of %d posts fail", a.bad, a.n)
			if a.mid > 0 {
				detail += fmt.Sprintf(", %d warn", a.mid)
			}
			if a.example != "" {
				detail += " - e.g. " + trimRunes(a.example, 90)
			}
		}
		e.add(id, ratio, statusFor(ratio), detail, "")
		last := &e.checks[len(e.checks)-1]
		last.Points = round2(a.points / float64(a.n))
	}
	es := model.ElementScore{Element: name, Score: round1(sum / float64(len(avail))), Available: true, Checks: e.checks}
	es.Grade, es.Band = scoring.Grade(es.Score), scoring.Band(es.Score)
	es.Summary = summarize(es)
	return es
}

// fixes lists failed and warning checks, most important first.
func fixes(els []model.ElementScore) []Fix {
	out := []Fix{}
	for _, e := range els {
		for _, c := range e.Checks {
			if c.Status != model.CheckFail && c.Status != model.CheckWarn {
				continue
			}
			f := Fix{RuleID: c.ID, Element: e.Element, Label: c.Label, Impact: c.Impact, Status: c.Status, Detail: c.Detail,
				Fix: c.Fix, Lost: round2(c.Max - c.Points), Sources: []model.Source{}}
			if r := ruleIndex[c.ID]; r != nil {
				f.Sources = append(f.Sources, r.Sources...)
				if f.Fix == "" {
					f.Fix = r.Fix
				}
			}
			var bad, of int
			if _, err := fmt.Sscanf(c.Detail, "%d of %d posts", &bad, &of); err == nil {
				f.Posts, f.Of = bad, of
				if i := strings.Index(c.Detail, ", "); i > 0 {
					var mid int
					if _, err := fmt.Sscanf(c.Detail[i+2:], "%d warn", &mid); err == nil {
						f.Posts += mid
					}
				}
			}
			out = append(out, f)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if ia, ib := impactRank(a.Impact), impactRank(b.Impact); ia != ib {
			return ia > ib
		}
		if sa, sb := statusRank(a.Status), statusRank(b.Status); sa != sb {
			return sa > sb
		}
		return a.Lost > b.Lost
	})
	return out
}

// ---------------------------------------------------------------------------
// numeric helpers
// ---------------------------------------------------------------------------

func round1(x float64) float64 { return math.Round(x*10) / 10 }
func round2(x float64) float64 { return math.Round(x*100) / 100 }

func clamp01(x float64) float64 {
	switch {
	case math.IsNaN(x), x < 0:
		return 0
	case x > 1:
		return 1
	}
	return x
}

func lerp(x, x0, x1, y0, y1 float64) float64 {
	if x1 == x0 {
		return y1
	}
	t := clamp01((x - x0) / (x1 - x0))
	return y0 + t*(y1-y0)
}

func median(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	m := len(s) / 2
	if len(s)%2 == 1 {
		return s[m]
	}
	return (s[m-1] + s[m]) / 2
}

func quote(xs []string, max int) string {
	if len(xs) > max {
		xs = append(append([]string(nil), xs[:max]...), "…")
	}
	return strings.Join(xs, ", ")
}
