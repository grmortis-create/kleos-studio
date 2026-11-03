package report

import (
	"strings"
	"testing"
	"time"

	"kleos/internal/insights"
	"kleos/internal/model"
	"kleos/internal/youtube"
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
	alert := model.Alert{Kind: model.AlertLowCTR, Severity: "high", To: last, Title: "Χαμηλό βίντεο", Message: "Γεια σου Μαρία!", CTR: 0.005, Reference: 0.018, Impressions: 749}
	liveRows := daysOf("live1", last, 5, 0, 900, 0)
	videos = append(videos, model.Video{ID: "live1", Title: "Το live", IsLive: true, Views: 4000}, model.Video{ID: "short1", Title: "Το short", IsShort: true, Views: 70})
	rows = append(append(rows, liveRows...), daysOf("short1", last, 3, 0, 20, 0)...)
	v2 := int64(99999)
	var channel []model.VideoDay
	for i := 0; i < 40; i++ {
		channel = append(channel, model.VideoDay{Day: at(last).AddDate(0, 0, -i).Format("2006-01-02"), Views: &v2})
	}
	audience := AppAudience{
		AgeGender:  []youtube.AgeGenderRow{{Age: "age18-24", Gender: "male", Percent: 70}, {Age: "age25-34", Gender: "female", Percent: 30}},
		Countries:  []youtube.CountryRow{{Country: "GR", Views: 90}, {Country: "CY", Views: 10}},
		Traffic:    []youtube.NamedViews{{Name: "YT_SEARCH", Views: 75}, {Name: "RELATED_VIDEO", Views: 25}},
		Devices:    []youtube.NamedViews{{Name: "MOBILE", Views: 80}, {Name: "TV", Views: 20}},
		Subscribed: []youtube.NamedViews{{Name: "SUBSCRIBED", Views: 40}, {Name: "UNSUBSCRIBED", Views: 60}},
		Content:    []youtube.NamedViews{{Name: "videoOnDemand", Views: 600}, {Name: "shorts", Views: 300}, {Name: "liveStream", Views: 100}},
	}
	reviews := map[string]*model.RetentionReview{"v1": {Summary: "Φεύγουν στη διαφήμιση.", NextVideo: []string{"Πιο σύντομη αρχή"}}}

	html, err := RenderCreatorApp(AppData{Creator: c, Videos: videos, Rows: rows, ChannelRows: channel, LastDay: last, Results: []ResultRow{new1, done}, Alerts: []model.Alert{alert},
		Audience: audience, Reviews: reviews, Agency: "ViewForge", Lang: "el", Now: now})
	if err != nil {
		t.Fatal(err)
	}
	s := string(html)
	for _, want := range []string{
		`name="viewport"`, "Μαρία", "Δεδομένα μέχρι 31 Οκτ", // an app on a phone
		"Αρχική", "Ειδοποιήσεις", "Αλλαγές", "Βίντεο", "Κοινό", // the five tabs
		"7 ημέρες", "28 ημέρες", "90 ημέρες", "2.799.972", "CTR thumbnail", "Βαθμός ViewForge", "7,1", "Περιγραφή", // home: periods, whole channel
		`<svg class="chart"`, "31 Οκτ", "CTR thumbnail ανά ημέρα", "Μέγιστο",
		"Από πού έρχονται οι προβολές", "Μεγάλα βίντεο", "60% · 600", "Τα υψηλότερα και τα χαμηλότερα", // split and ranks
		"Χαμηλό CTR", "CTR 0,5%", "συνήθως 1,8%", "749 εμφανίσεις", "Γεια σου Μαρία!", `class="badge">1<`, // alerts with their number
		"Όλα<small>4</small>", "Μεγάλα<small>2</small>", "Shorts<small>1</small>", "Live<small>1</small>", // the categories
		"Περισσότερες προβολές", "Λιγότερες προβολές", "Χαμηλό CTR", "Χαμηλός βαθμός", "Νεότερα", `class="vid live"`, `class="vid short"`, // sorting
		"Το live", "Το short", "Χωρίς προβολές", // all videos, also without views
		"Φεύγουν στη διαφήμιση.", "Πιο σύντομη αρχή", // the retention review
		"Αναζήτηση στο YouTube", "75%", "Κινητό", "Ελλάδα", "18-24", "Άνδρες", "Όχι συνδρομητές", // the audience
		"Αλλάξαμε: Περιγραφή, Thumbnail", "Βελτιώθηκε: CTR 3,0% → 6,0%", "Αλλάξαμε: Tags", "Μετράμε ακόμα", // the feed
		"Παλιά περιγραφή", "Νέα περιγραφή", "Νέο thumbnail", "0 από 7 ημέρες", // changes
		"https://youtu.be/v1", "<b>14.000</b> προβολές σε 28 ημέρες", "CTR <b>5,0%</b>", "8,2", // videos
		"Το &lt;βίντεο&gt;", "ViewForge · Ενημέρωση 3 Νοε 2026",
		"Τα καλύτερα thumbnails σου", `<div class="c">`, "Υψηλότερο CTR", "Κράτα τα επόμενα thumbnails συνεπή", // best thumbnails
	} {
		if !strings.Contains(s, want) {
			t.Errorf("no %q in the creator app", want)
		}
	}
	if strings.Contains(s, "generated/x.jpg") {
		t.Error("a local image path must not reach the creator")
	}
	for _, css := range []string{"--v:", "--w:", "--c:", "--u:"} {
		if !strings.Contains(s, css) {
			t.Errorf("no sorting place %q", css)
		}
	}
	// The newest item of the feed comes first.
	if strings.Index(s, "Αλλάξαμε: Tags") > strings.Index(s, `<div class="numb bad">`) {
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

func TestThumbAdvice(t *testing.T) {
	L := appLabels["el"]
	var videos []model.Video
	var best []ResultVideo
	for i := 0; i < 4; i++ { // the best: a face, text and bright colors
		id := "top" + string(rune('0'+i))
		videos = append(videos, model.Video{ID: id, Thumb: &model.ThumbMetrics{FaceCount: 1, TextLines: 1, Brightness: 0.7, Saturation: 0.7, Contrast: 0.4, Clutter: 0.2}})
		best = append(best, ResultVideo{ID: id})
	}
	for i := 0; i < 6; i++ { // the others: no face, no text, dark
		videos = append(videos, model.Video{ID: "o" + string(rune('0'+i)), Thumb: &model.ThumbMetrics{Brightness: 0.3, Saturation: 0.3, Contrast: 0.2, Clutter: 0.5}})
	}
	got := strings.Join(thumbAdvice(best, videos, L), " | ")
	for _, want := range []string{"Τα 4 από τα 4 καλύτερα δείχνουν πρόσωπο (τα υπόλοιπα: 0%)", "κείμενο", "πιο φωτεινά", "πιο έντονα χρώματα"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in %q", want, got)
		}
	}
	// With too few other thumbnails, it says nothing.
	if got := thumbAdvice(best, videos[:5], L); got != nil {
		t.Errorf("advice from too few thumbnails: %v", got)
	}
	// With no clear difference, it says nothing.
	var same []model.Video
	for i := 0; i < 10; i++ {
		id := "top" + string(rune('0'+i))
		same = append(same, model.Video{ID: id, Thumb: &model.ThumbMetrics{FaceCount: 1, Brightness: 0.5}})
	}
	if got := thumbAdvice(best, same, L); len(got) != 0 {
		t.Errorf("advice without a difference: %v", got)
	}
}

// A CTR on few impressions does not count in the sorting, and a period with
// little reach data gives no comparison.
func TestAppFairNumbers(t *testing.T) {
	L := appLabels["el"]
	few := appVideoOf(model.Video{ID: "a"}, insights.Summary{HasReach: true, Impressions: 3, CTR: 0}, nil, L, "el")
	if few.ctr != -1 || few.CTR != "0,0%" {
		t.Fatalf("few impressions: %+v", few)
	}
	many := appVideoOf(model.Video{ID: "b"}, insights.Summary{HasReach: true, Impressions: 500, CTR: 0.04}, nil, L, "el")
	if many.ctr != 0.04 {
		t.Fatalf("many impressions: %+v", many)
	}
	const last = "2026-10-31"
	end, _ := time.Parse("2006-01-02", last)
	// Reach data only for the last 28 days: the 28 days before have nothing to compare.
	rows := append(daysOf("v", last, 28, 100, 10, 0.05), daysOf("v", "2026-10-03", 3, 100, 10, 0.05)...)
	p := appPeriodOf(AppData{Rows: rows, LastDay: last}, end, 28, L, "el")
	for _, k := range p.KPIs {
		if k.Label == L["impressions"] && k.Delta != "" {
			t.Errorf("no fair base for impressions: %+v", k)
		}
	}
	full := append(daysOf("v", last, 28, 100, 10, 0.05), daysOf("v", "2026-10-03", 28, 50, 10, 0.05)...)
	p = appPeriodOf(AppData{Rows: full, LastDay: last}, end, 28, L, "el")
	found := false
	for _, k := range p.KPIs {
		if k.Label == L["impressions"] && k.Delta != "" {
			found = true
		}
	}
	if !found {
		t.Error("a full period must give a comparison")
	}
}
