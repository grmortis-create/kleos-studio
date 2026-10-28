package insights

import (
	"math"
	"testing"
	"time"

	"kleos/internal/model"
)

func ip(v int64) *int64     { return &v }
func fp(v float64) *float64 { return &v }

// days builds n daily rows starting at start with fixed values.
func days(video string, start time.Time, n int, views, impressions int64, ctr float64) []model.VideoDay {
	var out []model.VideoDay
	for i := 0; i < n; i++ {
		out = append(out, model.VideoDay{VideoID: video, Day: start.AddDate(0, 0, i).Format(dayLayout),
			Views: ip(views), MinutesWatched: fp(float64(views) * 2), AvgViewPercentage: fp(40), Impressions: ip(impressions), CTR: fp(ctr)})
	}
	return out
}

func TestSummarizeWeightsCTRByImpressions(t *testing.T) {
	rows := []model.VideoDay{
		{VideoID: "a", Day: "2026-10-01", Views: ip(100), Impressions: ip(1000), CTR: fp(0.10), AvgViewPercentage: fp(50)},
		{VideoID: "b", Day: "2026-10-01", Views: ip(300), Impressions: ip(9000), CTR: fp(0.02), AvgViewPercentage: fp(30)},
		{VideoID: "a", Day: "2026-10-05", Views: ip(999)}, // outside the period
	}
	s := Summarize(rows, "2026-10-01", "2026-10-02", 2)
	if s.Views != 400 || s.Impressions != 10000 || !s.HasReach {
		t.Fatalf("totals %+v", s)
	}
	// clicks = 100 + 180 = 280 of 10,000 impressions.
	if math.Abs(s.CTR-0.028) > 1e-9 {
		t.Fatalf("CTR %v, want 0.028 (weighted by impressions, not averaged)", s.CTR)
	}
	if math.Abs(s.AvgViewPercentage-35) > 1e-9 || s.ViewsPerDay != 200 {
		t.Fatalf("avg %% %v views/day %v", s.AvgViewPercentage, s.ViewsPerDay)
	}
	if pts := Series(rows, "", ""); len(pts) != 2 || pts[0].Impressions != 10000 {
		t.Fatalf("series %+v", pts)
	}
}

func TestCompareCTR(t *testing.T) {
	change := time.Date(2026, 9, 15, 14, 0, 0, 0, time.UTC)
	before := days("v", change.AddDate(0, 0, -28), 28, 300, 5000, 0.04)
	after := days("v", change.AddDate(0, 0, 1), 28, 420, 5000, 0.055)
	ch := model.Change{ID: 7, VideoID: "v", Field: "thumbnail", At: change}
	c := Compare(append(before, after...), ch, 28, "2026-10-13")
	if c.Metric != "ctr" || c.Verdict != VerdictImproved || c.Change < 0.37 || c.Change > 0.38 {
		t.Fatalf("comparison %+v", c)
	}
	if c.Before.Days != 28 || c.AfterDays != 28 {
		t.Fatalf("days %d %d", c.Before.Days, c.AfterDays)
	}

	// Only 5 days after the change so far: waiting.
	w := Compare(append(before, after[:5]...), ch, 28, after[4].Day)
	if w.Verdict != VerdictWaiting || w.AfterDays != 5 {
		t.Fatalf("waiting %+v", w)
	}
	// Same CTR after: no change.
	same := days("v", change.AddDate(0, 0, 1), 28, 300, 5000, 0.04)
	if n := Compare(append(before, same...), ch, 28, "2026-10-13"); n.Verdict != VerdictNoChange {
		t.Fatalf("no change %+v", n)
	}
	// Few impressions: too small to decide.
	small := append(days("v", change.AddDate(0, 0, -7), 7, 10, 20, 0.04), days("v", change.AddDate(0, 0, 1), 7, 10, 20, 0.09)...)
	if s := Compare(small, ch, 7, "2026-09-22"); s.Verdict != VerdictTooSmall {
		t.Fatalf("too small %+v", s)
	}
}

func TestCompareViewsWithoutReach(t *testing.T) {
	change := time.Date(2026, 9, 15, 9, 0, 0, 0, time.UTC)
	var rows []model.VideoDay
	for i := 1; i <= 7; i++ {
		rows = append(rows, model.VideoDay{VideoID: "v", Day: change.AddDate(0, 0, -i).Format(dayLayout), Views: ip(100)})
		rows = append(rows, model.VideoDay{VideoID: "v", Day: change.AddDate(0, 0, i).Format(dayLayout), Views: ip(160)})
	}
	c := Compare(rows, model.Change{VideoID: "v", At: change}, 7, "2026-09-22")
	if c.Metric != "views" || c.Verdict != VerdictImproved || math.Abs(c.Change-0.6) > 1e-9 {
		t.Fatalf("views comparison %+v", c)
	}
}
