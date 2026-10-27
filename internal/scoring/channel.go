package scoring

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"kleos/internal/model"
	"kleos/internal/socials"
)

// ScoreChannel aggregates already-scored videos (v.Scores set) and adds the
// channel-level element (about text, official links, keywords, consistency,
// upload cadence, branding). Videos without Scores are scored on the fly with
// ctx (or a context built from c and videos when ctx is nil).
//
// Overall = 0.85 * mean(video overall) + 0.15 * channel element (when both
// exist). TopIssues are sorted by impact (high 3, medium 2, low 1) x number of
// videos failing or warning; channel-level issues count as half the analysed
// videos (fail) or a quarter (warn).
func ScoreChannel(c *model.Creator, videos []model.Video, ctx *Context) model.ChannelScores {
	out := model.ChannelScores{Distribution: make([]int, 10), TopIssues: []model.IssueAgg{}}
	if ctx == nil {
		ctx = NewContext(c, videos, nil, DefaultWeights())
	}
	type acc struct {
		sum float64
		n   int
	}
	var title, desc, tags, thumb, links, overall acc
	issues := map[string]*model.IssueAgg{}
	var order []string
	for i := range videos {
		v := &videos[i]
		var s model.VideoScores
		if v.Scores != nil {
			s = *v.Scores
		} else {
			s = ScoreVideo(v, ctx)
		}
		out.VideosAnalyzed++
		if s.Overall > 0 {
			overall.sum += s.Overall
			overall.n++
			idx := int(math.Floor(s.Overall)) - 1
			if idx < 0 {
				idx = 0
			}
			if idx > 9 {
				idx = 9
			}
			out.Distribution[idx]++
		}
		for _, pair := range []struct {
			es *model.ElementScore
			a  *acc
		}{{&s.Title, &title}, {&s.Description, &desc}, {&s.Tags, &tags}, {&s.Thumbnail, &thumb}, {&s.Links, &links}} {
			es := pair.es
			if es.Available {
				pair.a.sum += es.Score
				pair.a.n++
			}
			for _, ch := range es.Checks {
				if ch.Status == model.CheckInfo {
					continue
				}
				ag := issues[ch.ID]
				if ag == nil {
					ag = &model.IssueAgg{CheckID: ch.ID, Element: es.Element, Label: ch.Label, Impact: ch.Impact, Fix: RuleFix(ch.ID)}
					if ag.Fix == "" {
						ag.Fix = ch.Fix
					}
					issues[ch.ID] = ag
					order = append(order, ch.ID)
				}
				ag.Total++
				if ch.Status == model.CheckFail || ch.Status == model.CheckWarn {
					ag.Count++
				}
				if ch.Status == model.CheckFail {
					out.IssueCount++
				}
			}
		}
	}
	mean := func(a acc) float64 {
		if a.n == 0 {
			return 0
		}
		return round1(a.sum / float64(a.n))
	}
	out.Title, out.Description, out.Tags, out.Thumbnail, out.Links = mean(title), mean(desc), mean(tags), mean(thumb), mean(links)

	out.ChannelElement = scoreChannelElement(c, videos, ctx)
	if out.ChannelElement.Available {
		out.Channel = out.ChannelElement.Score
	}
	vm := mean(overall)
	switch {
	case overall.n > 0 && out.ChannelElement.Available:
		out.Overall = round1(0.85*vm + 0.15*out.Channel)
	case overall.n > 0:
		out.Overall = vm
	case out.ChannelElement.Available:
		out.Overall = out.Channel
	}
	if out.Overall > 0 {
		out.Band = Band(out.Overall)
	}

	type ranked struct {
		ag  model.IssueAgg
		key float64
	}
	var rs []ranked
	for _, id := range order {
		ag := issues[id]
		if ag.Count == 0 {
			continue
		}
		rs = append(rs, ranked{*ag, float64(impactRank(ag.Impact) * ag.Count)})
	}
	half := math.Max(1, float64(out.VideosAnalyzed)/2)
	for _, ch := range out.ChannelElement.Checks {
		if ch.Status != model.CheckFail && ch.Status != model.CheckWarn {
			continue
		}
		w := half
		if ch.Status == model.CheckWarn {
			w = half / 2
		}
		if ch.Status == model.CheckFail {
			out.IssueCount++
		}
		fix := RuleFix(ch.ID)
		if ch.Fix != "" {
			fix = ch.Fix
		}
		rs = append(rs, ranked{model.IssueAgg{CheckID: ch.ID, Element: model.ElChannel, Label: ch.Label, Impact: ch.Impact, Count: 1, Total: 1, Fix: fix}, float64(impactRank(ch.Impact)) * w})
	}
	sort.SliceStable(rs, func(i, j int) bool {
		if rs[i].key != rs[j].key {
			return rs[i].key > rs[j].key
		}
		return rs[i].ag.CheckID < rs[j].ag.CheckID
	})
	for i, r := range rs {
		if i >= 12 {
			break
		}
		out.TopIssues = append(out.TopIssues, r.ag)
	}
	return out
}

func scoreChannelElement(c *model.Creator, videos []model.Video, ctx *Context) model.ElementScore {
	if c == nil {
		return unavailable(model.ElChannel, "no creator data")
	}
	e := newElem(model.ElChannel)
	now := ctx.now()
	about := strings.TrimSpace(c.Description)

	// --- about length
	wc := len(words(about))
	switch {
	case wc >= 100:
		e.add("channel.about_length", 1, model.CheckPass, fmt.Sprintf("%d words", wc), "")
	case wc >= 50:
		e.add("channel.about_length", 0.6, model.CheckWarn, fmt.Sprintf("%d words", wc), "Expand the channel description to 100-200 words.")
	case wc > 0:
		e.add("channel.about_length", 0.3, model.CheckWarn, fmt.Sprintf("%d words - very short", wc), "Write 100-200 words: who the channel is for, what you post, how often.")
	default:
		e.add("channel.about_length", 0, model.CheckFail, "No channel description", "Write a 100-200 word channel description that starts with your main topic.")
	}

	// --- keywords in the first 150 characters
	var topics [][]string
	var topicNames []string
	for _, k := range Keywords(videos, 8) {
		if ks := contentKeys(k.Term); len(ks) > 0 {
			topics = append(topics, ks)
			topicNames = append(topicNames, k.Term)
		}
	}
	for _, kw := range c.Keywords {
		if ks := contentKeys(kw); len(ks) > 0 {
			topics = append(topics, ks)
			topicNames = append(topicNames, kw)
		}
	}
	switch {
	case about == "":
		e.add("channel.about_keywords", 0, model.CheckFail, "No channel description", "Start the channel description with your main topic.")
	case len(topics) == 0:
		e.info("channel.about_keywords", "No channel topics known yet")
	default:
		hookKeys := map[string]bool{}
		for _, w := range words(firstRunes(about, hookRunes)) {
			if w.content() {
				hookKeys[w.key] = true
			}
		}
		found := ""
		for i, t := range topics {
			if containsAll(hookKeys, t) {
				found = topicNames[i]
				break
			}
		}
		if found != "" {
			e.add("channel.about_keywords", 1, model.CheckPass, "Opens with the topic '"+found+"'", "")
		} else {
			e.add("channel.about_keywords", 0.4, model.CheckWarn, "The first 150 characters do not mention the channel's main topics", "Mention "+quoteList(topicNames, 3)+" in the first sentence.")
		}
	}

	// --- profile links
	seen := map[string]bool{}
	for _, l := range c.Links {
		if u := socials.Normalize(l.URL); u != "" {
			seen[u] = true
		}
	}
	switch n := len(seen); {
	case n >= 3:
		e.add("channel.links", 1, model.CheckPass, fmt.Sprintf("%d profile links", n), "")
	case n >= 1:
		e.add("channel.links", 0.6, model.CheckWarn, fmt.Sprintf("%d profile link(s)", n), "Add your main socials and website as channel links (they are the only clickable links for Shorts viewers).")
	default:
		e.add("channel.links", 0.1, model.CheckFail, "No channel profile links", "Add your main socials and website as channel links.")
	}

	// --- contact e-mail
	email := ""
	switch {
	case len(c.Emails) > 0:
		email = c.Emails[0]
	case c.Socials[model.PlatEmail] != "":
		email = socials.CanonicalURL(model.PlatEmail, c.Socials[model.PlatEmail])
	default:
		if es := socials.ExtractEmails(about); len(es) > 0 {
			email = es[0]
		}
	}
	if email != "" {
		e.add("channel.email", 1, model.CheckPass, "Contact: "+email, "")
	} else {
		e.add("channel.email", 0.3, model.CheckWarn, "No public business e-mail", "Add a business e-mail to the About section (Για συνεργασίες: ...).")
	}

	// --- channel keywords
	switch n := len(c.Keywords); {
	case n >= 5:
		e.add("channel.keywords", 1, model.CheckPass, fmt.Sprintf("%d channel keywords", n), "")
	case n >= 1:
		e.add("channel.keywords", 0.6, model.CheckWarn, fmt.Sprintf("%d channel keywords", n), "Add 5-15 channel keywords (Greek and Greeklish).")
	default:
		e.add("channel.keywords", 0.25, model.CheckWarn, "No channel keywords", "Add 5-15 channel keywords in YouTube Studio > Settings > Channel.")
	}

	// --- handle
	if h := strings.TrimSpace(c.Handle); h != "" {
		if !strings.HasPrefix(h, "@") {
			h = "@" + h
		}
		e.add("channel.handle", 1, model.CheckPass, h, "")
	} else {
		e.add("channel.handle", 0.3, model.CheckWarn, "No @handle", "Claim a short @handle that matches your other platforms.")
	}

	// --- cadence
	upw := c.UploadsPerWeek
	var last *time.Time
	if c.LastUploadAt != nil && !c.LastUploadAt.IsZero() {
		t := *c.LastUploadAt
		last = &t
	}
	if len(videos) > 0 {
		var newest time.Time
		recent := 0
		for i := range videos {
			pa := videos[i].PublishedAt
			if pa.After(newest) {
				newest = pa
			}
			if !pa.IsZero() && now.Sub(pa) <= 90*24*time.Hour && !pa.After(now.Add(24*time.Hour)) {
				recent++
			}
		}
		if last == nil && !newest.IsZero() {
			last = &newest
		}
		if upw == 0 && recent > 0 {
			upw = float64(recent) / (90.0 / 7.0)
		}
	}
	if upw == 0 && last == nil {
		e.info("channel.cadence", "Upload history unknown")
	} else {
		ratio := 1.0
		var parts []string
		if upw > 0 || last != nil {
			cr := 0.3
			switch {
			case upw >= 1:
				cr = 1
			case upw >= 0.5:
				cr = 0.8
			case upw >= 0.25:
				cr = 0.55
			case upw > 0:
				cr = 0.3
			}
			ratio = math.Min(ratio, cr)
			parts = append(parts, fmt.Sprintf("%.1f uploads/week", upw))
		}
		if last != nil {
			days := now.Sub(*last).Hours() / 24
			rr := 0.05
			switch {
			case days <= 30:
				rr = 1
			case days <= 60:
				rr = 0.7
			case days <= 90:
				rr = 0.45
			case days <= 180:
				rr = 0.2
			}
			ratio = math.Min(ratio, rr)
			parts = append(parts, fmt.Sprintf("last upload %.0f days ago", math.Max(0, days)))
		}
		e.auto("channel.cadence", ratio, strings.Join(parts, ", "), "Publish on a regular, sustainable schedule (at least weekly).")
	}

	// --- description template consistency
	descCount := 0
	lineFreq := map[string]int{}
	for i := range videos {
		ls := descLines(videos[i].Description)
		if len(ls) == 0 {
			continue
		}
		descCount++
		for l := range ls {
			lineFreq[l]++
		}
	}
	if descCount < 4 {
		e.info("channel.template", "Need 4+ videos with descriptions")
	} else {
		top := 0
		for _, f := range lineFreq {
			if f > top {
				top = f
			}
		}
		share := float64(top) / float64(descCount)
		d := fmt.Sprintf("Shared block in %.0f%% of descriptions", share*100)
		switch {
		case share >= 0.8:
			e.add("channel.template", 1, model.CheckPass, d, "")
		case share >= 0.5:
			e.add("channel.template", 0.6, model.CheckWarn, d, "Apply the same default description (socials, links) to every upload.")
		default:
			e.add("channel.template", 0.3, model.CheckWarn, d+" - no consistent template", "Set a default description in YouTube Studio > Settings > Upload defaults.")
		}
	}

	// --- thumbnail style
	var palettes [][]rgb
	for i := range videos {
		if t := videos[i].Thumb; t != nil {
			if pc := parseColors(t.DominantColors); len(pc) > 0 {
				palettes = append(palettes, pc)
			}
		}
	}
	if len(palettes) < 4 {
		e.info("channel.thumb_style", "Need 4+ analysed thumbnails")
	} else {
		_, best := brandColors(palettes, 0.4)
		d := fmt.Sprintf("Most recurring accent colour in %.0f%% of thumbnails", best*100)
		switch {
		case best >= 0.4:
			e.add("channel.thumb_style", 1, model.CheckPass, d, "")
		case best >= 0.25:
			e.add("channel.thumb_style", 0.6, model.CheckWarn, d, "Use 1-2 brand colours in every thumbnail.")
		default:
			e.add("channel.thumb_style", 0.3, model.CheckWarn, d+" - no recognisable style", "Pick 1-2 brand colours and a recurring layout for thumbnails.")
		}
	}

	// --- thumbnail text style
	scoreChannelTextStyle(e, videos)

	// --- language consistency
	langs := map[string]int{}
	n := 0
	for i := range videos {
		t := videos[i].Title
		if utf8.RuneCountInString(strings.TrimSpace(t)) < 3 {
			continue
		}
		l := DetectLanguage(t)
		if l == "mixed" {
			l = "el"
		}
		langs[l]++
		n++
	}
	if n < 4 {
		e.info("channel.language", "Need 4+ titles")
	} else {
		top, topL := 0, ""
		for l, k := range langs {
			if k > top || (k == top && l < topL) {
				top, topL = k, l
			}
		}
		share := float64(top) / float64(n)
		d := fmt.Sprintf("%.0f%% of titles in %s", share*100, langName(topL))
		switch {
		case share >= 0.8:
			e.add("channel.language", 1, model.CheckPass, d, "")
		case share >= 0.6:
			e.add("channel.language", 0.6, model.CheckWarn, d, "Keep titles in one language; use YouTube's title translations for the other audience.")
		default:
			e.add("channel.language", 0.3, model.CheckWarn, d+" - mixed languages", "Pick one main language for titles; translate the rest with YouTube's translations feature.")
		}
	}
	return e.result("")
}

func langName(l string) string {
	switch l {
	case "el":
		return "Greek"
	case "en":
		return "English"
	case "mixed":
		return "mixed Greek/English"
	}
	return "other languages"
}

// Opportunity is the 0-100 lead value of a creator: big / growing audience,
// active uploads and weak optimization score high.
func Opportunity(c *model.Creator) float64 { return OpportunityAt(c, time.Now()) }

// OpportunityAt is Opportunity evaluated at a given time:
//
//	100 * (0.30 audience + 0.30 weakness + 0.20 activity + 0.10 reach + 0.10 greek)
//
// audience: subscribers on a log scale, 1.0 in the 10k-1M sweet spot,
// ramping from 1k, decaying to 0.5 at 10M (very big channels have teams).
// weakness: (10 - overall) / 9 (0.5 when not audited yet).
// activity: 0.6 recency of the last upload + 0.4 uploads per week.
// reach: median views / subscribers on a log scale (0.5% -> 0, 15% -> 1).
// greek: share of Greek script (or language) of the channel.
func OpportunityAt(c *model.Creator, now time.Time) float64 {
	if c == nil {
		return 0
	}
	aud := audienceScore(float64(c.Subscribers))
	weak := 0.5
	if c.Scores.Overall > 0 {
		weak = clamp01((10 - c.Scores.Overall) / 9)
	}
	rec, cad := 0.5, 0.5
	if c.LastUploadAt != nil && !c.LastUploadAt.IsZero() {
		days := now.Sub(*c.LastUploadAt).Hours() / 24
		switch {
		case days <= 14:
			rec = 1
		case days <= 30:
			rec = 0.85
		case days <= 90:
			rec = lerp(days, 30, 90, 0.85, 0.4)
		case days <= 180:
			rec = lerp(days, 90, 180, 0.4, 0.1)
		default:
			rec = 0
		}
		cad = 0.1
	}
	if c.UploadsPerWeek > 0 {
		cad = clamp01(c.UploadsPerWeek)
	}
	act := 0.6*rec + 0.4*cad
	reach := 0.5
	if c.Subscribers > 0 && c.MedianViews > 0 {
		r := float64(c.MedianViews) / float64(c.Subscribers)
		reach = clamp01(lerp(math.Log10(r), math.Log10(0.005), math.Log10(0.15), 0, 1))
	}
	greek := 0.3
	switch {
	case c.GreekRatio > 0:
		greek = clamp01(c.GreekRatio / 0.7)
	case c.Language == "el":
		greek = 1
	case c.Language == "mixed":
		greek = 0.6
	case c.Language == "en":
		greek = 0.1
	}
	v := 100 * (0.30*aud + 0.30*weak + 0.20*act + 0.10*reach + 0.10*greek)
	return round1(v)
}

func audienceScore(s float64) float64 {
	switch {
	case s <= 0:
		return 0
	case s < 1000:
		return 0.1 * s / 1000
	case s < 10000:
		return 0.1 + 0.9*math.Log10(s/1000)
	case s <= 1e6:
		return 1
	case s <= 1e7:
		return 1 - 0.5*math.Log10(s/1e6)
	default:
		return 0.4
	}
}
