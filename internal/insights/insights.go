// Package insights turns the owner's YouTube Analytics data into summaries
// and before/after results of applied changes. All numbers come from one
// channel at a time; data of different channels is never combined.
package insights

import (
	"math"
	"sort"
	"time"

	"kleos/internal/model"
)

const dayLayout = "2006-01-02"

// Summary is the performance of one video or a whole channel in a period.
type Summary struct {
	From              string  `json:"from"`
	To                string  `json:"to"`
	Days              int     `json:"days"` // days with data
	Views             int64   `json:"views"`
	EngagedViews      int64   `json:"engagedViews"`
	WatchHours        float64 `json:"watchHours"`
	AvgViewDuration   float64 `json:"avgViewDuration"`   // seconds, weighted by views
	AvgViewPercentage float64 `json:"avgViewPercentage"` // 0-100, weighted by views
	Impressions       int64   `json:"impressions"`
	Clicks            float64 `json:"clicks"` // impressions × CTR
	CTR               float64 `json:"ctr"`    // clicks / impressions, 0-1
	HasReach          bool    `json:"hasReach"`
	Likes             int64   `json:"likes"`
	Comments          int64   `json:"comments"`
	Shares            int64   `json:"shares"`
	SubscribersGained int64   `json:"subscribersGained"`
	SubscribersLost   int64   `json:"subscribersLost"`
	ViewsPerDay       float64 `json:"viewsPerDay"`
	ImpressionsPerDay float64 `json:"impressionsPerDay"`
}

func i64(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

func f64(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
}

// Summarize adds up the rows between from and to (inclusive, "" = open).
// periodDays (0 = count of days with data) is the divisor of the per-day values.
func Summarize(rows []model.VideoDay, from, to string, periodDays int) Summary {
	s := Summary{From: from, To: to}
	days := map[string]bool{}
	var durW, pctW, durViews, pctViews float64
	for _, r := range rows {
		if (from != "" && r.Day < from) || (to != "" && r.Day > to) {
			continue
		}
		days[r.Day] = true
		v := i64(r.Views)
		s.Views += v
		s.EngagedViews += i64(r.EngagedViews)
		s.WatchHours += f64(r.MinutesWatched) / 60
		if r.AvgViewDuration != nil && v > 0 {
			durW += *r.AvgViewDuration * float64(v)
			durViews += float64(v)
		}
		if r.AvgViewPercentage != nil && v > 0 {
			pctW += *r.AvgViewPercentage * float64(v)
			pctViews += float64(v)
		}
		if r.Impressions != nil {
			s.HasReach = true
			s.Impressions += *r.Impressions
			s.Clicks += float64(*r.Impressions) * f64(r.CTR)
		}
		s.Likes += i64(r.Likes)
		s.Comments += i64(r.Comments)
		s.Shares += i64(r.Shares)
		s.SubscribersGained += i64(r.SubscribersGained)
		s.SubscribersLost += i64(r.SubscribersLost)
	}
	s.Days = len(days)
	if durViews > 0 {
		s.AvgViewDuration = durW / durViews
	}
	if pctViews > 0 {
		s.AvgViewPercentage = pctW / pctViews
	}
	if s.Impressions > 0 {
		s.CTR = s.Clicks / float64(s.Impressions)
	}
	n := periodDays
	if n <= 0 {
		n = s.Days
	}
	if n > 0 {
		s.ViewsPerDay = float64(s.Views) / float64(n)
		s.ImpressionsPerDay = float64(s.Impressions) / float64(n)
	}
	s.WatchHours = math.Round(s.WatchHours*10) / 10
	return s
}

// MergeChannel takes the totals from the whole channel and the impressions and
// CTR from the videos, because YouTube reports those only per video. Without
// channel totals it returns the sum of the videos.
func MergeChannel(channel, videos Summary, hasChannel bool) Summary {
	if !hasChannel {
		return videos
	}
	channel.Impressions, channel.Clicks, channel.CTR = videos.Impressions, videos.Clicks, videos.CTR
	channel.HasReach, channel.ImpressionsPerDay = videos.HasReach, videos.ImpressionsPerDay
	return channel
}

// SeriesWithChannel is Series with the views and watch time of the whole
// channel, and the impressions and CTR of the videos.
func SeriesWithChannel(channel, rows []model.VideoDay, from, to string) []DayPoint {
	points := Series(rows, from, to)
	if len(channel) == 0 {
		return points
	}
	reach := make(map[string]DayPoint, len(points))
	for _, p := range points {
		reach[p.Day] = p
	}
	out := Series(channel, from, to)
	for i := range out {
		if r, ok := reach[out[i].Day]; ok {
			out[i].Impressions, out[i].CTR, out[i].HasReach = r.Impressions, r.CTR, r.HasReach
		}
	}
	return out
}

// DayPoint is one day of a channel (all its videos together).
type DayPoint struct {
	Day         string  `json:"day"`
	Views       int64   `json:"views"`
	WatchHours  float64 `json:"watchHours"`
	Impressions int64   `json:"impressions"`
	CTR         float64 `json:"ctr"` // 0-1, 0 when no impressions
	HasReach    bool    `json:"hasReach"`
}

// Series returns one point per day (sorted), over all rows.
func Series(rows []model.VideoDay, from, to string) []DayPoint {
	by := map[string]*DayPoint{}
	clicks := map[string]float64{}
	for _, r := range rows {
		if (from != "" && r.Day < from) || (to != "" && r.Day > to) {
			continue
		}
		p := by[r.Day]
		if p == nil {
			p = &DayPoint{Day: r.Day}
			by[r.Day] = p
		}
		p.Views += i64(r.Views)
		p.WatchHours += f64(r.MinutesWatched) / 60
		if r.Impressions != nil {
			p.HasReach = true
			p.Impressions += *r.Impressions
			clicks[r.Day] += float64(*r.Impressions) * f64(r.CTR)
		}
	}
	out := make([]DayPoint, 0, len(by))
	for d, p := range by {
		if p.Impressions > 0 {
			p.CTR = clicks[d] / float64(p.Impressions)
		}
		p.WatchHours = math.Round(p.WatchHours*100) / 100
		out = append(out, *p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Day < out[j].Day })
	return out
}

// LastDay returns the newest day in rows ("" when empty).
func LastDay(rows []model.VideoDay) string {
	last := ""
	for _, r := range rows {
		if r.Day > last {
			last = r.Day
		}
	}
	return last
}

// ---------------------------------------------------------------------------
// before / after
// ---------------------------------------------------------------------------

// Verdicts of a comparison.
const (
	VerdictWaiting  = "waiting"   // the after window is not complete yet
	VerdictImproved = "improved"  // significantly better
	VerdictWorse    = "worse"     // significantly worse
	VerdictNoChange = "no_change" // no significant difference
	VerdictTooSmall = "too_small" // not enough impressions / views to decide
)

// MinImpressions on each side before a CTR difference is judged (YouTube:
// judge CTR only with "a substantial number of impressions").
const MinImpressions = 1000

// MinViews on each side before a views-per-day difference is judged.
const MinViews = 200

// Comparison is the result of one applied change in one window.
type Comparison struct {
	ChangeID  int64     `json:"changeId"`
	VideoID   string    `json:"videoId"`
	Field     string    `json:"field"`
	At        time.Time `json:"at"`
	Window    int       `json:"window"` // days on each side
	Before    Summary   `json:"before"`
	After     Summary   `json:"after"`
	AfterDays int       `json:"afterDays"` // days of the after window with data so far
	// Metric is "ctr" when impressions exist on both sides, else "views".
	Metric  string  `json:"metric"`
	Change  float64 `json:"change"` // relative change of the metric (0.12 = +12 %)
	Z       float64 `json:"z"`
	Verdict string  `json:"verdict"`
	Note    string  `json:"note,omitempty"`
}

// Compare measures a change: window days before (the change day excluded)
// against window days after. lastDay is the newest day with data.
func Compare(rows []model.VideoDay, ch model.Change, window int, lastDay string) Comparison {
	day := ch.At.UTC().Truncate(24 * time.Hour)
	beforeFrom := day.AddDate(0, 0, -window).Format(dayLayout)
	beforeTo := day.AddDate(0, 0, -1).Format(dayLayout)
	afterFrom := day.AddDate(0, 0, 1).Format(dayLayout)
	afterTo := day.AddDate(0, 0, window).Format(dayLayout)
	c := Comparison{ChangeID: ch.ID, VideoID: ch.VideoID, Field: ch.Field, At: ch.At, Window: window}
	c.Before = Summarize(rows, beforeFrom, beforeTo, window)
	afterEnd := afterTo
	if lastDay != "" && lastDay < afterEnd {
		afterEnd = lastDay
	}
	full := 0
	if afterEnd >= afterFrom {
		if t1, err := time.Parse(dayLayout, afterEnd); err == nil {
			full = int(t1.Sub(day).Hours()/24 + 0.5)
		}
	}
	c.After = Summarize(rows, afterFrom, afterEnd, max(full, 1))
	c.AfterDays = c.After.Days

	if c.Before.HasReach && c.After.HasReach && c.Before.Impressions > 0 && c.After.Impressions > 0 {
		c.Metric = "ctr"
		if c.Before.CTR > 0 {
			c.Change = c.After.CTR/c.Before.CTR - 1
		}
		c.Z = twoProportionZ(c.Before.Clicks, float64(c.Before.Impressions), c.After.Clicks, float64(c.After.Impressions))
		if c.Before.Impressions < MinImpressions || c.After.Impressions < MinImpressions {
			c.Verdict = VerdictTooSmall
			c.Note = "fewer than 1,000 impressions on one side"
		}
	} else {
		c.Metric = "views"
		if c.Before.ViewsPerDay > 0 {
			c.Change = c.After.ViewsPerDay/c.Before.ViewsPerDay - 1
		}
		// Poisson test of the daily rates.
		b := c.Before.ViewsPerDay * float64(window)
		a := c.After.ViewsPerDay * float64(window)
		if a+b > 0 {
			c.Z = (a - b) / math.Sqrt(a+b)
		}
		if c.Before.Views < MinViews || c.After.Views < MinViews {
			c.Verdict = VerdictTooSmall
			c.Note = "too few views to decide"
		}
		if c.Note == "" {
			c.Note = "no impressions data yet: views per day compared"
		}
	}
	if full < window {
		c.Verdict = VerdictWaiting
		return c
	}
	if c.Verdict == "" {
		switch {
		case c.Z >= 1.96:
			c.Verdict = VerdictImproved
		case c.Z <= -1.96:
			c.Verdict = VerdictWorse
		default:
			c.Verdict = VerdictNoChange
		}
	}
	return c
}

// twoProportionZ tests whether rate 2 differs from rate 1.
func twoProportionZ(x1, n1, x2, n2 float64) float64 {
	if n1 <= 0 || n2 <= 0 {
		return 0
	}
	p1, p2 := x1/n1, x2/n2
	p := (x1 + x2) / (n1 + n2)
	se := math.Sqrt(p * (1 - p) * (1/n1 + 1/n2))
	if se == 0 {
		return 0
	}
	return (p2 - p1) / se
}
