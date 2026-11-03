package insights

import (
	"strings"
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

func TestRevivalAlerts(t *testing.T) {
	const last = "2026-10-28"
	end, _ := time.Parse(dayLayout, last)
	old := end.AddDate(0, 0, -200)
	var videos []AlertVideo
	var rows []model.VideoDay
	// Eight healthy videos set the usual CTR of the channel: 6 %.
	for _, id := range []string{"g1", "g2", "g3", "g4", "g5", "g6", "g7", "g8"} {
		videos = append(videos, AlertVideo{ID: id, PublishedAt: old})
		rows = append(rows, ctrDays(id, last, 28, 300, 0.06)...)
	}
	add := func(v AlertVideo, impr int64, ctr float64) {
		videos = append(videos, v)
		rows = append(rows, ctrDays(v.ID, last, 28, impr, ctr)...)
	}
	add(AlertVideo{ID: "old", Title: "Old", PublishedAt: old}, 500, 0.03)                               // the largest win
	add(AlertVideo{ID: "older", PublishedAt: old}, 50, 0.04)                                            // a smaller win
	add(AlertVideo{ID: "changedLong", PublishedAt: old, LastChange: end.AddDate(0, 0, -60)}, 100, 0.04) // measured long ago
	add(AlertVideo{ID: "new", PublishedAt: end.AddDate(0, 0, -20)}, 500, 0.05)                          // too new
	add(AlertVideo{ID: "few", PublishedAt: old}, 5, 0.01)                                               // too few impressions
	add(AlertVideo{ID: "changed", PublishedAt: old, LastChange: end.AddDate(0, 0, -10)}, 500, 0.05)     // still measured
	add(AlertVideo{ID: "short", IsShort: true, PublishedAt: old}, 500, 0.01)                            // no thumbnail click
	add(AlertVideo{ID: "unknownDate"}, 500, 0.05)                                                       // no date, no age

	got := RevivalAlerts(videos, rows, last)
	var ids []string
	for _, a := range got {
		ids = append(ids, a.VideoID)
	}
	if strings.Join(ids, ",") != "old,changedLong,older" {
		t.Fatalf("revivals %v", ids)
	}
	a := got[0]
	if a.ID != "revival:old" || a.Kind != model.AlertRevival || a.Impressions != 14000 || a.AgeDays != 200 || a.From != "2026-10-01" {
		t.Fatalf("revival %+v", a)
	}
	// 14,000 impressions × (6 % - 3 %) = about 420 more clicks in 28 days.
	if a.Reference < 0.0599 || a.Reference > 0.0601 || a.ExtraClicks < 415 || a.ExtraClicks > 425 {
		t.Fatalf("estimate %+v", a)
	}
}

// A channel with too few videos has no usual CTR to compare with.
func TestRevivalNeedsAChannelReference(t *testing.T) {
	end, _ := time.Parse(dayLayout, "2026-10-28")
	vids := []AlertVideo{{ID: "only", PublishedAt: end.AddDate(0, -6, 0)}}
	if got := RevivalAlerts(vids, ctrDays("only", "2026-10-28", 28, 300, 0.02), "2026-10-28"); len(got) != 0 {
		t.Fatalf("revivals %+v", got)
	}
}
