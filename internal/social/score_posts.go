package social

import (
	"fmt"
	"math"
	"strings"
	"time"

	"kleos/internal/model"
)

// ---------------------------------------------------------------------------
// caption + hashtags (per post)
// ---------------------------------------------------------------------------

// ScoreCaption rates the caption and the hashtags of a post (used for AI
// rewrites too).
func ScoreCaption(acc *Account, p *Post, ctx *Context, topics []string) (caption, hashtags model.ElementScore) {
	if p.NoCaption {
		r := "the caption is not provided by this data source"
		return unavailable(ElCaption, r), unavailable(ElHashtags, r)
	}
	if p.Kind == KindStory {
		return unavailable(ElCaption, "stories have no caption"), unavailable(ElHashtags, "stories have no caption")
	}
	text := strings.TrimSpace(p.Caption)
	tags := Hashtags(text)
	var topical, generic []string
	for _, t := range tags {
		if IsGenericTag(t) {
			generic = append(generic, "#"+t)
		} else {
			topical = append(topical, t)
		}
	}
	kw := append(append([]string(nil), topics...), topical...)
	plain := plainText(text)

	ce := newElem(ElCaption)
	he := newElem(ElHashtags)
	if acc.Platform == TikTok {
		ttCaption(ce, text, plain, kw, topical, p)
		ttHashtags(he, tags, topical, generic)
	} else {
		igCaption(ce, text, plain, kw, topical)
		igHashtags(he, tags, generic)
	}
	return ce.result(""), he.result("")
}

func igCaption(e *elem, text, plain string, kw, topical []string) {
	if text == "" {
		e.add("ig.caption.first_line", 0, model.CheckFail, "No caption", "")
		e.add("ig.caption.keywords_where", 0, model.CheckFail, "No caption", "")
		e.add("ig.caption.cta", 0, model.CheckFail, "No caption", "")
		return
	}
	head := plainText(firstRunes(text, 125))
	switch {
	case wordCount(head) < 3:
		e.add("ig.caption.first_line", 0.2, model.CheckFail, "The first 125 characters are only hashtags, mentions or emoji", "")
	case len(MatchTopics(head, kw)) > 0:
		e.add("ig.caption.first_line", 1, model.CheckPass, "Keyword "+quote(MatchTopics(head, kw), 2)+" in the first 125 characters", "")
	case len(MatchTopics(plain, kw)) > 0:
		e.add("ig.caption.first_line", 0.5, model.CheckWarn, "The keyword comes after the first 125 characters", "")
	case len(kw) == 0:
		e.add("ig.caption.first_line", 0.5, model.CheckWarn, "No topic keyword known to look for", "")
	default:
		e.add("ig.caption.first_line", 0.2, model.CheckFail, "No topic keyword in the first 125 characters", "")
	}
	if len(MatchTopics(plain, kw)) > 0 || len(topical) > 0 {
		e.add("ig.caption.keywords_where", 1, model.CheckPass, "Keywords or topical hashtags in the caption", "")
	} else {
		e.add("ig.caption.keywords_where", 0, model.CheckFail, "No keyword or topical hashtag in the caption", "")
	}
	if c, ok := hasCTA(text, captionCTA, nil); ok {
		e.add("ig.caption.cta", 1, model.CheckPass, "Asks: “"+c+"”", "")
	} else if asksQuestion(plain) {
		e.add("ig.caption.cta", 1, model.CheckPass, "Asks a question", "")
	} else {
		e.add("ig.caption.cta", 0, model.CheckFail, "No ask to send, save or reply", "")
	}
	if n := Runes(text); n > IGCaptionMax {
		e.add("ig.caption.length", 0, model.CheckFail, fmt.Sprintf("%d characters (limit 2,200)", n), "")
	} else {
		e.add("ig.caption.length", 1, model.CheckPass, fmt.Sprintf("%d characters", n), "")
	}
}

func igHashtags(e *elem, tags, generic []string) {
	n := len(tags)
	switch {
	case n == 0:
		e.add("ig.hashtags.count", 0.5, model.CheckWarn, "No hashtags", "")
	case n > IGHashtagMax:
		e.add("ig.hashtags.count", 0, model.CheckFail, fmt.Sprintf("%d hashtags (Instagram now allows 5)", n), "")
	case len(generic) > 0:
		r := 1 - 0.5*float64(len(generic))/float64(n)
		e.add("ig.hashtags.count", r, model.CheckWarn, fmt.Sprintf("%d hashtags, generic: %s", n, quote(generic, 3)), "")
	default:
		e.add("ig.hashtags.count", 1, model.CheckPass, fmt.Sprintf("%d topical hashtags", n), "")
	}
}

func ttCaption(e *elem, text, plain string, kw, topical []string, p *Post) {
	if text == "" {
		e.add("tt.caption.keywords", 0, model.CheckFail, "No caption", "")
		return
	}
	switch m := MatchTopics(plain, kw); {
	case len(m) > 0:
		e.add("tt.caption.keywords", 1, model.CheckPass, "Keyword "+quote(m, 2)+" in the caption", "")
	case len(topical) > 0:
		e.add("tt.caption.keywords", 0.5, model.CheckWarn, "The topic is only inside hashtags", "")
	case len(kw) == 0:
		e.add("tt.caption.keywords", 0.5, model.CheckWarn, "No topic keyword known to look for", "")
	default:
		e.add("tt.caption.keywords", 0, model.CheckFail, "No topic keyword in the caption", "")
	}
	n := UTF16Len(text)
	note := ""
	if p.Source == SourceOAuth && Runes(text) == 150 {
		note = " (TikTok's API may cut descriptions at 150)"
	}
	switch {
	case n <= TTCaptionAPI:
		e.add("tt.caption.length", 1, model.CheckPass, fmt.Sprintf("%d characters%s", Runes(text), note), "")
	case n <= TTCaptionApp:
		e.add("tt.caption.length", 0.6, model.CheckWarn, fmt.Sprintf("%d UTF-16 units: over the API limit of 2,200", n), "")
	default:
		e.add("tt.caption.length", 0, model.CheckFail, fmt.Sprintf("%d characters (limit 4,000)", Runes(text)), "")
	}
}

func ttHashtags(e *elem, tags, topical, generic []string) {
	n, t := len(tags), len(topical)
	detail := fmt.Sprintf("%d hashtags (%d topical)", n, t)
	if len(generic) > 0 {
		detail += ", generic: " + quote(generic, 3)
	}
	switch {
	case n > TTHashtagMax:
		e.add("tt.hashtags.count", 0, model.CheckFail, fmt.Sprintf("%d hashtags (TikTok caps posts at 5)", n), "")
	case t >= 2 && t <= 3:
		e.add("tt.hashtags.count", 1, model.CheckPass, detail, "")
	case t == 1 || t >= 4:
		e.add("tt.hashtags.count", 0.6, model.CheckWarn, detail, "")
	case n == 0:
		e.add("tt.hashtags.count", 0.2, model.CheckFail, "No hashtags", "")
	default:
		e.add("tt.hashtags.count", 0.2, model.CheckFail, "Only generic hashtags: "+quote(generic, 3), "")
	}
}

// ---------------------------------------------------------------------------
// format (per post): aspect ratio, resolution, duration
// ---------------------------------------------------------------------------

const ratio916 = 9.0 / 16.0

func near(x, target, tol float64) bool { return math.Abs(x-target) <= target*tol }

func scoreFormat(acc *Account, p *Post) model.ElementScore {
	e := newElem(ElFormat)
	if p.Kind == KindStory {
		return unavailable(ElFormat, "stories are not rated")
	}
	video := p.IsVideo()
	src := ""
	if p.SizeFromCover {
		src = " (cover image)"
	}
	if p.Width > 0 && p.Height > 0 {
		r := float64(p.Width) / float64(p.Height)
		size := fmt.Sprintf("%dx%d%s", p.Width, p.Height, src)
		id := "ig.reel.format"
		if acc.Platform == TikTok {
			id = "tt.reel.format"
		}
		switch {
		case video && near(r, ratio916, 0.02):
			if !p.SizeFromCover && p.Width < 1080 {
				e.add(id, 0.7, model.CheckWarn, size+": 9:16 but under 1080 px wide", "")
			} else {
				e.add(id, 1, model.CheckPass, size+": 9:16", "")
			}
		case video && r < 1:
			e.add(id, 0.5, model.CheckWarn, size+": vertical but not 9:16", "")
		case video:
			e.add(id, 0, model.CheckFail, size+": square or landscape", "")
		case near(r, 0.75, 0.02) || near(r, 0.8, 0.02):
			e.add(id, 1, model.CheckPass, size+": portrait 3:4 / 4:5", "")
		case r < 0.75:
			e.add(id, 0.7, model.CheckWarn, size+": taller than 3:4, cropped in the feed", "")
		case near(r, 1, 0.02):
			e.add(id, 0.6, model.CheckWarn, size+": square, cropped in the 3:4 grid", "")
		default:
			e.add(id, 0.4, model.CheckWarn, size+": landscape, small in the feed", "")
		}
	}
	d := p.DurationSec
	if video && d > 0 {
		dur := fmt.Sprintf("%.0f s", d)
		if acc.Platform == TikTok {
			switch {
			case (d >= 15 && d <= 30) || (d >= 120 && d <= 180):
				e.add("tt.reel.length", 1, model.CheckPass, dur, "")
			default:
				e.add("tt.reel.length", 0.6, model.CheckWarn, dur+": outside 15-30 s and 120-180 s", "")
			}
			if acc.Followers >= 10000 {
				if d > 60 {
					e.add("tt.reel.monetize_len", 1, model.CheckPass, dur, "")
				} else {
					e.add("tt.reel.monetize_len", 0.5, model.CheckWarn, dur+": 1 minute or less, not paid by Creator Rewards", "")
				}
			} else {
				e.info("tt.reel.monetize_len", "Creator Rewards needs 10,000 followers")
			}
		} else {
			if d <= 180 {
				e.add("ig.reel.length_reach", 1, model.CheckPass, dur, "")
			} else {
				e.add("ig.reel.length_reach", 0, model.CheckFail, dur+": over 3 minutes, not shown to new audiences", "")
			}
			switch {
			case d >= 15 && d <= 90:
				e.add("ig.reel.length_sweet", 1, model.CheckPass, dur, "")
			case d > 90 && d <= 180:
				e.add("ig.reel.length_sweet", 0.6, model.CheckWarn, dur+": longer than 90 s", "")
			case d < 15:
				e.add("ig.reel.length_sweet", 0.5, model.CheckWarn, dur+": under 15 s", "")
			default:
				e.add("ig.reel.length_sweet", 0.2, model.CheckFail, dur+": over 3 minutes", "")
			}
		}
	}
	return e.result("the size and duration of this post are unknown")
}

// ---------------------------------------------------------------------------
// cadence
// ---------------------------------------------------------------------------

func scoreCadence(acc *Account, sorted []Post, ctx *Context) model.ElementScore {
	e := newElem(ElCadence)
	id, passRate := "ig.cadence.weekly", 3.0
	if acc.Platform == TikTok {
		id, passRate = "tt.cadence.weekly", 2.0
	}
	ref := ctx.now()
	if !acc.FetchedAt.IsZero() && acc.FetchedAt.Before(ref) {
		ref = acc.FetchedAt // rate as of the data (an older export)
	}
	var dated []Post
	for _, p := range sorted {
		if !p.PostedAt.IsZero() && p.Kind != KindStory {
			dated = append(dated, p)
		}
	}
	if len(dated) == 0 {
		return unavailable(ElCadence, "no dated posts")
	}
	n := 0
	from := ref.Add(-28 * 24 * time.Hour)
	for _, p := range dated {
		if p.PostedAt.After(from) && !p.PostedAt.After(ref.Add(time.Hour)) {
			n++
		}
	}
	rate := float64(n) / 4
	detail := fmt.Sprintf("%.1f posts a week (%d in the 28 days to %s)", rate, n, ref.Format("2 Jan 2006"))
	if n == 0 {
		days := int(ref.Sub(dated[0].PostedAt).Hours() / 24)
		detail = fmt.Sprintf("No post in the 28 days to %s (last one %d days earlier)", ref.Format("2 Jan 2006"), days)
	}
	switch {
	case rate >= passRate:
		e.add(id, 1, model.CheckPass, detail, "")
	case rate >= 1:
		e.add(id, lerp(rate, 1, passRate, 0.45, 0.84), model.CheckWarn, detail, "")
	default:
		e.add(id, rate*0.4, model.CheckFail, detail, "")
	}
	return e.result("")
}

// ---------------------------------------------------------------------------
// engagement
// ---------------------------------------------------------------------------

// Benchmarks (Socialinsider 2026, brands with 1K-1M followers) by length.
type bracket struct {
	upTo  float64 // seconds, inclusive
	bench float64 // percent
}

var (
	// Instagram Reels: (likes + comments) / followers.
	igBench = []bracket{{30, 0.28}, {45, 0.30}, {60, 0.35}, {90, 0.30}, {120, 0.30}, {180, 0.33}, {math.Inf(1), 0.15}}
	// TikTok: (likes + comments + shares) / views.
	ttBench = []bracket{{15, 5.90}, {30, 6.00}, {60, 4.20}, {90, 4.80}, {120, 5.15}, {180, 5.50}, {math.Inf(1), 5.90}}
)

const (
	igBenchUnknown = 0.30 // the typical bracket when the Reel length is unknown
	ttBenchUnknown = 5.35 // mean of the brackets
)

func benchFor(bs []bracket, d, unknown float64) float64 {
	if d <= 0 {
		return unknown
	}
	for _, b := range bs {
		if d <= b.upTo {
			return b.bench
		}
	}
	return unknown
}

func scoreEngagement(acc *Account, sorted []Post, ctx *Context) model.ElementScore {
	e := newElem(ElEngagement)
	ref := ctx.now()
	var ratios, ers []float64
	limit := RecentPosts
	if acc.Platform == TikTok {
		for _, p := range sorted {
			if len(ratios) >= limit {
				break
			}
			if !p.HasCounts || p.Views <= 0 || ref.Sub(p.PostedAt) < freshAge {
				continue
			}
			er := float64(p.Likes+p.Comments+p.Shares) / float64(p.Views) * 100
			ers = append(ers, er)
			ratios = append(ratios, er/benchFor(ttBench, p.DurationSec, ttBenchUnknown))
		}
		if len(ratios) == 0 {
			e.info("tt.engagement.rate", "No videos with view counts (connect the account; data exports have no views)")
			return e.result("no view counts")
		}
		m := median(ratios)
		e.auto("tt.engagement.rate", m, fmt.Sprintf("Median %.2f%% per view over %d videos = %.0f%% of the 2026 benchmark", median(ers), len(ers), m*100), "")
		return e.result("")
	}
	if acc.Followers <= 0 {
		e.info("ig.engagement.rate", "Follower count unknown - enter it manually or connect the account")
	} else {
		for _, p := range sorted {
			if len(ratios) >= limit {
				break
			}
			if !p.IsVideo() || !p.HasCounts || ref.Sub(p.PostedAt) < freshAge {
				continue
			}
			er := float64(p.Likes+p.Comments) / float64(acc.Followers) * 100
			ers = append(ers, er)
			ratios = append(ratios, er/benchFor(igBench, p.DurationSec, igBenchUnknown))
		}
		if len(ratios) == 0 {
			e.info("ig.engagement.rate", "No Reels with like and comment counts (the benchmark exists for Reels)")
		} else {
			m := median(ratios)
			e.auto("ig.engagement.rate", m, fmt.Sprintf("Median %.2f%% per follower over %d Reels = %.0f%% of the 2026 benchmark", median(ers), len(ers), m*100), "")
		}
	}
	// Watch time, likes per reach, sends per reach: reported, not scored.
	var watch, likes, sends []float64
	for _, p := range sorted {
		if !p.HasInsights || p.Reach <= 0 || len(likes) >= limit {
			continue
		}
		likes = append(likes, float64(p.Likes)/float64(p.Reach)*100)
		sends = append(sends, float64(p.Shares)/float64(p.Reach)*100)
		if p.AvgWatchSec > 0 {
			watch = append(watch, p.AvgWatchSec)
		}
	}
	if len(likes) > 0 {
		d := fmt.Sprintf("Median over %d posts: likes per reach %.1f%%, sends per reach %.2f%%", len(likes), median(likes), median(sends))
		if len(watch) > 0 {
			d += fmt.Sprintf(", average watch time %.1f s", median(watch))
		}
		e.info("ig.reel.signals", d)
	} else {
		e.info("ig.reel.signals", "Needs the creator's insights: connect the Instagram account")
	}
	return e.result("no engagement data")
}
