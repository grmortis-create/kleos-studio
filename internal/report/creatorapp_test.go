package report

import (
	"strings"
	"testing"

	"kleos/internal/insights"
	"kleos/internal/model"
)

func TestRenderCreatorApp(t *testing.T) {
	const last = "2026-10-31"
	now := at("2026-11-03")
	c := &model.Creator{Title: "Μαρία", ChannelID: "UCx", AvatarURL: "https://example.com/a.jpg"}
	c.Scores.Overall, c.Scores.Title, c.Scores.Description = 7.1, 8.8, 3.6
	rows := append(daysOf("v1", last, 28, 1000, 500, 0.05), daysOf("v1", "2026-10-03", 28, 1000, 250, 0.04)...)
	videos := []model.Video{
		{ID: "v1", Title: "Το <βίντεο>", ThumbnailURL: "https://i.ytimg.com/vi/v1/mqdefault.jpg", Scores: &model.VideoScores{Overall: 8.2}},
		{ID: "v2", Title: "Χωρίς προβολές"},
	}
	done := ResultRow{VideoID: "v1", Title: "Το <βίντεο>", Day: "2026-10-05", Fields: []string{"description", "thumbnail"},
		Items: []ResultItem{{Field: "description", Old: "Παλιά περιγραφή", New: "Νέα περιγραφή"}, {Field: "thumbnail", New: "generated/x.jpg"}}}
	done.Result = insights.Comparison{Window: 28, Metric: "ctr", Verdict: insights.VerdictImproved,
		Before: insights.Summary{CTR: 0.03, ViewsPerDay: 50}, After: insights.Summary{CTR: 0.06, ViewsPerDay: 1200}}
	new1 := ResultRow{VideoID: "v1", Title: "Νέο", Day: "2026-11-02", Fields: []string{"tags"}, Measuring: true, Items: []ResultItem{{Field: "tags", Old: "α", New: "β"}}}
	new1.Result = insights.Comparison{Window: 7, Metric: "views", AfterDays: 0}
	alert := model.Alert{Kind: model.AlertLowCTR, Severity: "high", To: last, Title: "Χαμηλό βίντεο", Message: "Γεια σου Μαρία! CTR 0,5%"}

	html, err := RenderCreatorApp(AppData{Creator: c, Videos: videos, Rows: rows, LastDay: last, Results: []ResultRow{new1, done}, Alerts: []model.Alert{alert}, Agency: "ViewForge", Lang: "el", Now: now})
	if err != nil {
		t.Fatal(err)
	}
	s := string(html)
	for _, want := range []string{
		`name="viewport"`, "Μαρία", "Δεδομένα μέχρι 31 Οκτ", // an app on a phone
		"Αρχική", "Ειδοποιήσεις", "Αλλαγές", "Βίντεο", // the four tabs
		"Προβολές", "14.000", "&#43;100%", "CTR thumbnail", "Βαθμός ViewForge", "7,1", "Περιγραφή", // home
		`<svg class="chart"`, "31 Οκτ",
		"Χαμηλό CTR", "Γεια σου Μαρία! CTR 0,5%", `class="badge">1<`, // alerts
		"Αλλάξαμε: Περιγραφή, Thumbnail", "Βελτιώθηκε: CTR 3,0% → 6,0%", "Αλλάξαμε: Tags", "Μετράμε ακόμα", // the feed
		"Παλιά περιγραφή", "Νέα περιγραφή", "Νέο thumbnail", "0 από 7 ημέρες", // changes
		"https://youtu.be/v1", "14.000 προβολές σε 28 ημέρες", "CTR 5,0%", "8,2", // videos
		"Το &lt;βίντεο&gt;", "ViewForge · Ενημέρωση 3 Νοε 2026",
		"Τα καλύτερα thumbnails σου", `<div class="c">`, // best thumbnails
	} {
		if !strings.Contains(s, want) {
			t.Errorf("no %q in the creator app", want)
		}
	}
	if strings.Contains(s, "generated/x.jpg") {
		t.Error("a local image path must not reach the creator")
	}
	if strings.Contains(s, "Χωρίς προβολές") {
		t.Error("a video without views in the period must not be listed")
	}
	// The newest item of the feed comes first.
	if strings.Index(s, "Αλλάξαμε: Tags") > strings.Index(s, "Χαμηλό CTR") {
		t.Error("the feed must start with the newest item")
	}

	// A new channel has clear empty states, and English works.
	html, err = RenderCreatorApp(AppData{Creator: &model.Creator{Title: "New"}, LastDay: last, Lang: "en", Now: now})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Nothing new", "No changes yet", "No video data yet", "Data until 31 Oct"} {
		if !strings.Contains(string(html), want) {
			t.Errorf("no %q on an empty page", want)
		}
	}
	if _, err := RenderCreatorApp(AppData{Creator: c, LastDay: "bad"}); err == nil {
		t.Error("a bad last day must fail")
	}
}

func TestBestThumbs(t *testing.T) {
	const last = "2026-10-31"
	byVideo := map[string][]model.VideoDay{
		"low":   daysOf("low", last, 28, 100, 10, 0.02),
		"high":  daysOf("high", last, 28, 100, 10, 0.09),
		"mid":   daysOf("mid", last, 28, 100, 10, 0.05),
		"few":   daysOf("few", last, 28, 2, 1, 0.5),      // too few impressions
		"short": daysOf("short", last, 28, 100, 10, 0.5), // no thumbnail click
	}
	videos := []model.Video{{ID: "low", Title: "low"}, {ID: "high", Title: "high"}, {ID: "mid", Title: "mid"}, {ID: "few", Title: "few"}, {ID: "short", Title: "short", IsShort: true}}
	got := BestThumbs(videos, byVideo, "2026-10-01", last, 2)
	if len(got) != 2 || got[0].Title != "high" || got[1].Title != "mid" || got[0].Impressions != 2800 {
		t.Fatalf("best %+v", got)
	}
}
