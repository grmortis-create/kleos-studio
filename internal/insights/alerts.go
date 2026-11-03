package insights

import (
	"sort"
	"time"

	"kleos/internal/model"
)

// CTR alerts. All numbers come from one channel: its own videos give the
// reference CTR. A rule fires only with enough impressions, so small numbers
// do not give false alarms.
const (
	AlertMinImpressions  = 300  // last 7 days
	alertRefImpressions  = 200  // a video counts for the channel median from this many (28 days)
	ABMinImpressions     = 1000 // last 7 days: enough traffic for YouTube's Test & Compare
	alertLowFactor       = 0.7  // CTR at most 70 % of the reference
	alertHighFactor      = 0.5  // at most 50 %: high severity
	abTestFactor         = 0.9  // A/B idea: at least 10 % below the median
	alertDropZ           = -1.96
	alertRecentDays      = 7
	alertBaselineDays    = 28
	alertMinVideosMedian = 2
)

// AlertVideo is the part of a video the alert rules need.
type AlertVideo struct {
	ID        string
	Title     string
	Thumbnail string
	IsShort   bool
	// PublishedAt and LastChange (the last new title or thumbnail) are used
	// by the old video revival.
	PublishedAt time.Time
	LastChange  time.Time
}

type ctrSum struct{ impr, clicks float64 }

func (s ctrSum) ctr() float64 {
	if s.impr <= 0 {
		return 0
	}
	return s.clicks / s.impr
}

// CTRAlerts finds the videos of one channel whose thumbnail CTR needs
// attention in the 7 days up to lastDay: a CTR far below the channel's
// median, a CTR that fell against the video's previous 4 weeks, and good
// candidates for an A/B test. Shorts are skipped (the Shorts feed has no
// thumbnail click).
func CTRAlerts(videos []AlertVideo, rows []model.VideoDay, lastDay string) []model.Alert {
	end, err := time.Parse(dayLayout, lastDay)
	if err != nil || len(videos) == 0 {
		return nil
	}
	recentFrom := end.AddDate(0, 0, -(alertRecentDays - 1)).Format(dayLayout)
	baseFrom := end.AddDate(0, 0, -(alertRecentDays + alertBaselineDays - 1)).Format(dayLayout)
	monthFrom := end.AddDate(0, 0, -(alertBaselineDays - 1)).Format(dayLayout)

	recent := map[string]*ctrSum{}
	before := map[string]*ctrSum{} // the 4 weeks before the recent 7 days
	month := map[string]*ctrSum{}  // the last 4 weeks (channel median)
	add := func(m map[string]*ctrSum, id string, impr, ctr float64) {
		s := m[id]
		if s == nil {
			s = &ctrSum{}
			m[id] = s
		}
		s.impr += impr
		s.clicks += impr * ctr
	}
	for _, r := range rows {
		if r.Impressions == nil || r.CTR == nil || r.Day > lastDay {
			continue
		}
		impr, ctr := float64(*r.Impressions), *r.CTR
		switch {
		case r.Day >= recentFrom:
			add(recent, r.VideoID, impr, ctr)
		case r.Day >= baseFrom:
			add(before, r.VideoID, impr, ctr)
		}
		if r.Day >= monthFrom {
			add(month, r.VideoID, impr, ctr)
		}
	}

	median := channelMedianCTR(videos, month)

	var out []model.Alert
	for _, v := range videos {
		r := recent[v.ID]
		if v.IsShort || r == nil || r.impr < AlertMinImpressions {
			continue
		}
		ctr7 := r.ctr()
		a := model.Alert{VideoID: v.ID, Title: v.Title, Thumbnail: v.Thumbnail, CTR: ctr7, Impressions: int64(r.impr),
			From: recentFrom, To: lastDay}
		b := before[v.ID]
		switch {
		case b != nil && b.impr >= AlertMinImpressions && b.ctr() > 0 && ctr7 <= alertLowFactor*b.ctr() &&
			twoProportionZ(b.clicks, b.impr, r.clicks, r.impr) <= alertDropZ:
			a.Kind, a.Reference, a.RefLabel = model.AlertCTRDrop, b.ctr(), "its previous 4 weeks"
		case median > 0 && ctr7 <= alertLowFactor*median:
			a.Kind, a.Reference, a.RefLabel = model.AlertLowCTR, median, "the channel's usual CTR"
		case median > 0 && r.impr >= ABMinImpressions && ctr7 <= abTestFactor*median:
			a.Kind, a.Reference, a.RefLabel = model.AlertABTest, median, "the channel's usual CTR"
		default:
			continue
		}
		switch {
		case a.Kind == model.AlertABTest:
			a.Severity = "low"
		case ctr7 <= alertHighFactor*a.Reference:
			a.Severity = "high"
		default:
			a.Severity = "medium"
		}
		a.ID = a.Kind + ":" + v.ID
		out = append(out, a)
	}
	rank := map[string]int{"high": 0, "medium": 1, "low": 2}
	sort.SliceStable(out, func(i, j int) bool {
		if rank[out[i].Severity] != rank[out[j].Severity] {
			return rank[out[i].Severity] < rank[out[j].Severity]
		}
		return out[i].Impressions > out[j].Impressions
	})
	return out
}

// channelMedianCTR is the usual CTR of a channel: the median over its long
// videos with enough impressions (0 with too few videos).
func channelMedianCTR(videos []AlertVideo, month map[string]*ctrSum) float64 {
	var rates []float64
	for _, v := range videos {
		if v.IsShort {
			continue
		}
		if s := month[v.ID]; s != nil && s.impr >= alertRefImpressions {
			rates = append(rates, s.ctr())
		}
	}
	if len(rates) < alertMinVideosMedian {
		return 0
	}
	sort.Float64s(rates)
	n := len(rates)
	if n%2 == 0 {
		return (rates[n/2-1] + rates[n/2]) / 2
	}
	return rates[n/2]
}

// Old video revival: a video that is not new, that YouTube still shows a lot,
// and that few viewers click. A new title and thumbnail have the most to win
// there, because the impressions already exist.
const (
	RevivalMinAgeDays     = 60
	RevivalMinImpressions = 500  // last 28 days
	revivalFactor         = 0.85 // CTR at most 85 % of the channel's usual CTR
	revivalMax            = 10   // per channel, the largest wins
)

// RevivalAlerts finds the old videos of one channel worth a new title and
// thumbnail, the largest possible win first. A video with a new title or
// thumbnail in the last 28 days is skipped: that change is still measured.
func RevivalAlerts(videos []AlertVideo, rows []model.VideoDay, lastDay string) []model.Alert {
	end, err := time.Parse(dayLayout, lastDay)
	if err != nil || len(videos) == 0 {
		return nil
	}
	from := end.AddDate(0, 0, -(alertBaselineDays - 1)).Format(dayLayout)
	month := map[string]*ctrSum{}
	for _, r := range rows {
		if r.Impressions == nil || r.CTR == nil || r.Day < from || r.Day > lastDay {
			continue
		}
		s := month[r.VideoID]
		if s == nil {
			s = &ctrSum{}
			month[r.VideoID] = s
		}
		s.impr += float64(*r.Impressions)
		s.clicks += float64(*r.Impressions) * *r.CTR
	}
	median := channelMedianCTR(videos, month)
	if median <= 0 {
		return nil
	}
	var out []model.Alert
	for _, v := range videos {
		s := month[v.ID]
		if v.IsShort || s == nil || s.impr < RevivalMinImpressions || v.PublishedAt.IsZero() {
			continue
		}
		age := int(end.Sub(v.PublishedAt).Hours() / 24)
		if age < RevivalMinAgeDays || s.ctr() > revivalFactor*median {
			continue
		}
		if !v.LastChange.IsZero() && v.LastChange.After(end.AddDate(0, 0, -alertBaselineDays)) {
			continue
		}
		out = append(out, model.Alert{ID: model.AlertRevival + ":" + v.ID, Kind: model.AlertRevival, Severity: "low",
			VideoID: v.ID, Title: v.Title, Thumbnail: v.Thumbnail, CTR: s.ctr(), Impressions: int64(s.impr),
			Reference: median, RefLabel: "the channel's usual CTR", From: from, To: lastDay, AgeDays: age,
			ExtraClicks: int64(s.impr * (median - s.ctr()))})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ExtraClicks > out[j].ExtraClicks })
	if len(out) > revivalMax {
		out = out[:revivalMax]
	}
	return out
}
