package insights

import (
	"testing"
	"time"

	"kleos/internal/model"
)

// ctrDays builds daily rows for one video: n days ending at last, with the
// given impressions and CTR per day.
func ctrDays(id, last string, n int, impr int64, ctr float64) []model.VideoDay {
	end, _ := time.Parse(dayLayout, last)
	var out []model.VideoDay
	for i := 0; i < n; i++ {
		im, c := impr, ctr
		out = append(out, model.VideoDay{VideoID: id, Day: end.AddDate(0, 0, -i).Format(dayLayout), Impressions: &im, CTR: &c})
	}
	return out
}

func shift(rows []model.VideoDay, d int) []model.VideoDay {
	for i := range rows {
		t, _ := time.Parse(dayLayout, rows[i].Day)
		rows[i].Day = t.AddDate(0, 0, d).Format(dayLayout)
	}
	return rows
}

func TestCTRAlerts(t *testing.T) {
	const last = "2026-10-28"
	videos := []AlertVideo{{ID: "good"}, {ID: "good2"}, {ID: "drop"}, {ID: "low"}, {ID: "ab"}, {ID: "few"}, {ID: "short", IsShort: true}}
	var rows []model.VideoDay
	// Healthy videos set the channel median (about 6 %).
	rows = append(rows, ctrDays("good", last, 28, 200, 0.06)...)
	rows = append(rows, ctrDays("good2", last, 28, 150, 0.065)...)
	// drop: 7 % for weeks, then 2.5 % in the last 7 days.
	rows = append(rows, shift(ctrDays("drop", last, 28, 100, 0.07), -7)...)
	rows = append(rows, ctrDays("drop", last, 7, 100, 0.025)...)
	// low: always about 3 % (half the channel median), no drop.
	rows = append(rows, ctrDays("low", last, 35, 80, 0.028)...)
	// ab: lots of impressions, a bit below the median.
	rows = append(rows, ctrDays("ab", last, 28, 400, 0.05)...)
	// few: a very low CTR but too few impressions to say anything.
	rows = append(rows, ctrDays("few", last, 7, 10, 0.005)...)
	// short: the Shorts feed is not a thumbnail click.
	rows = append(rows, ctrDays("short", last, 28, 500, 0.01)...)

	got := map[string]model.Alert{}
	for _, a := range CTRAlerts(videos, rows, last) {
		got[a.VideoID] = a
	}
	if a := got["drop"]; a.Kind != model.AlertCTRDrop || a.Severity != "high" || a.RefLabel != "its previous 4 weeks" || a.Impressions != 700 {
		t.Errorf("drop: %+v", a)
	}
	if a := got["low"]; a.Kind != model.AlertLowCTR || a.Severity != "high" {
		t.Errorf("low: %+v", a)
	}
	if a := got["ab"]; a.Kind != model.AlertABTest || a.Severity != "low" || a.ID != "ab_test:ab" {
		t.Errorf("ab: %+v", a)
	}
	for _, id := range []string{"good", "good2", "few", "short"} {
		if a, ok := got[id]; ok {
			t.Errorf("%s must not alert: %+v", id, a)
		}
	}
	if a := got["drop"]; a.From != "2026-10-22" || a.To != last {
		t.Errorf("period %s..%s", a.From, a.To)
	}
}

// One video alone cannot give a channel median: no low-CTR alert from it.
func TestCTRAlertsNeedsAChannelReference(t *testing.T) {
	rows := ctrDays("only", "2026-10-28", 28, 300, 0.02)
	if got := CTRAlerts([]AlertVideo{{ID: "only"}}, rows, "2026-10-28"); len(got) != 0 {
		t.Fatalf("alerts without a reference: %+v", got)
	}
}
