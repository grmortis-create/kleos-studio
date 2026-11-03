package report

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"kleos/internal/insights"
	"kleos/internal/model"
	"kleos/internal/youtube"
)

// daysOf builds daily rows of one video: n days ending at last.
func daysOf(id, last string, n int, impr, views int64, ctr float64) []model.VideoDay {
	end, _ := time.Parse("2006-01-02", last)
	var out []model.VideoDay
	for i := 0; i < n; i++ {
		im, c, v := impr, ctr, views
		out = append(out, model.VideoDay{VideoID: id, Day: end.AddDate(0, 0, -i).Format("2006-01-02"), Impressions: &im, CTR: &c, Views: &v})
	}
	return out
}

func at(day string) time.Time {
	t, _ := time.Parse("2006-01-02", day)
	return t.Add(12 * time.Hour)
}

func TestBuildResultRows(t *testing.T) {
	const last = "2026-11-01"
	// Before the change on 1 Oct: 3 % CTR. After: 6 %.
	rows := append(daysOf("v1", "2026-09-30", 40, 100, 50, 0.03), daysOf("v1", last, 31, 100, 80, 0.06)...)
	byVideo := map[string][]model.VideoDay{"v1": rows, "v2": daysOf("v2", last, 4, 10, 5, 0.05)}
	videos := map[string]model.Video{"v1": {ID: "v1", Title: "First"}, "v2": {ID: "v2", Title: "Second"}}
	changes := []model.Change{
		{VideoID: "v1", Field: "title", OldValue: "Old", NewValue: "New", Published: true, At: at("2026-10-01")},
		{VideoID: "v1", Field: "thumbnail", Published: true, At: at("2026-10-01")}, // the same day: the same result
		{VideoID: "v1", Field: "tags", At: at("2026-10-01")},                       // not published: not counted
		{VideoID: "v2", Field: "description", Published: true, At: at("2026-10-29")},
		{VideoID: "v2", Field: "title", Published: true, At: at("2026-08-01")}, // long before the period
	}
	got := BuildResultRows(changes, videos, byVideo, "2026-10-01", "2026-10-31", last)
	if len(got) != 2 {
		t.Fatalf("rows %+v", got)
	}
	if got[0].VideoID != "v2" || !got[0].Measuring {
		t.Fatalf("newest first and still measuring: %+v", got[0])
	}
	r := got[1]
	if r.VideoID != "v1" || len(r.Fields) != 2 || r.OldTitle != "Old" || r.NewTitle != "New" {
		t.Fatalf("group %+v", r)
	}
	if r.Result.Window != 28 || r.Result.Verdict != insights.VerdictImproved || r.Measuring {
		t.Fatalf("result %+v", r.Result)
	}

	// A change from September whose 28 days end in the period stays in.
	late := []model.Change{{VideoID: "v1", Field: "title", Published: true, At: at("2026-09-20")}}
	if got := BuildResultRows(late, videos, byVideo, "2026-10-01", "2026-10-31", last); len(got) != 1 {
		t.Fatalf("late rows %+v", got)
	}
}

func TestRenderResults(t *testing.T) {
	const last = "2026-10-31"
	c := &model.Creator{Title: "Μαρία", ChannelID: "UCx", AvatarURL: "https://example.com/a.jpg"}
	rows := daysOf("v1", last, 31, 1000, 500, 0.05)
	cur := insights.Summarize(rows, "2026-10-01", last, 31)
	row := ResultRow{VideoID: "v1", Title: "Το <βίντεο>", Thumb: "https://i.ytimg.com/vi/v1/mqdefault.jpg", Day: "2026-10-05", Fields: []string{"title", "thumbnail"}, OldTitle: "Παλιός", NewTitle: "Νέος"}
	row.Result = insights.Comparison{Window: 28, Metric: "ctr", Verdict: insights.VerdictImproved,
		Before: insights.Summary{CTR: 0.03, ViewsPerDay: 50}, After: insights.Summary{CTR: 0.06, ViewsPerDay: 1200}}
	html, err := RenderResults(ResultsData{Creator: c, Month: "2026-10", From: "2026-10-01", To: last, Current: cur,
		Previous: insights.Summary{Views: 10000, Days: 31, HasReach: true, CTR: 0.04, Impressions: 100},
		Rows:     []ResultRow{row}, Top: []ResultVideo{{Title: "Κορυφαίο", Views: 12345, CTR: 0.05, HasCTR: true}},
		Next: []model.Alert{{Kind: model.AlertRevival, Title: "Παλιό βίντεο"}}, Agency: "ViewForge", Lang: "el"})
	if err != nil {
		t.Fatal(err)
	}
	s := string(html)
	for _, want := range []string{"Οκτώβριος 2026", "Μαρία", "CTR 3,0% → 6,0%", "Βελτιώθηκε", "Τίτλος, Thumbnail", "Προβολές ανά ημέρα 50 → 1.200",
		"Κορυφαίο", "12.345", "Παλιό βίντεο με περιθώριο", "&#43;55%", "1 αλλαγή σε 1 βίντεο", "95%", "Το &lt;βίντεο&gt;"} {
		if !strings.Contains(s, want) {
			t.Errorf("no %q in the report", want)
		}
	}

	// A month that is not finished says so.
	html, err = RenderResults(ResultsData{Creator: c, Month: "2026-11", From: "2026-11-01", To: "2026-11-02", Lang: "en"})
	if err != nil {
		t.Fatal(err)
	}
	if s := string(html); !strings.Contains(s, "November 2026 (so far, 2 Nov)") || !strings.Contains(s, "We published no changes") {
		t.Errorf("partial month: %s", s)
	}
}

func TestRenderMediaKit(t *testing.T) {
	now := at("2026-11-01")
	c := &model.Creator{Title: "Μαρία", Handle: "@maria", Subscribers: 96700, Links: []model.SocialLink{{Platform: "instagram", URL: "https://instagram.com/maria"}}}
	var videos []model.Video
	for i := 0; i < 12; i++ {
		videos = append(videos, model.Video{ID: "v", Views: 1000, Privacy: "public", PublishedAt: now.AddDate(0, 0, -8-i*5)})
	}
	videos = append(videos,
		model.Video{Views: 999999, Privacy: "public", PublishedAt: now.AddDate(0, 0, -1)},               // too new
		model.Video{Views: 999999, Privacy: "unlisted", PublishedAt: now.AddDate(0, 0, -9)},             // not public
		model.Video{Views: 999999, Privacy: "public", IsLive: true, PublishedAt: now.AddDate(0, 0, -9)}, // a live stream
		model.Video{Views: 500, IsShort: true, Privacy: "public", PublishedAt: now.AddDate(0, 0, -10)})
	sum := insights.Summarize(daysOf("v", "2026-10-30", 90, 1000, 500, 0.05), "2026-08-02", "2026-10-30", 90)
	ages := []youtube.AgeGenderRow{{Age: "age18-24", Gender: "male", Percent: 50}, {Age: "age18-24", Gender: "female", Percent: 10}, {Age: "age65-", Gender: "user_specified", Percent: 40}}
	countries := []youtube.CountryRow{{Country: "GR", Views: 700}, {Country: "CY", Views: 100}, {Country: "DE", Views: 50}, {Country: "US", Views: 50}, {Country: "GB", Views: 50}, {Country: "XX", Views: 30}, {Country: "FR", Views: 20}}
	html, err := RenderMediaKit(MediaKitData{Creator: c, Videos: videos, Days: 90, Summary: sum, AgeGender: ages, Countries: countries,
		Top: []ResultVideo{{Title: "Κορυφαίο", Views: 5000}}, Email: "hello@example.com", Lang: "el", Now: now})
	if err != nil {
		t.Fatal(err)
	}
	s := string(html)
	for _, want := range []string{"Media Kit", "Μαρία", "96.700", "1.000", "τελευταία 10 βίντεο", "500", "18-24", "65&#43;", "60%", "Άνδρες", "Γυναίκες", "50%", "Ελλάδα", "70%", "Άλλες χώρες", "5%", "instagram", "hello@example.com", "Κορυφαίο", "5,0%"} {
		if !strings.Contains(s, want) {
			t.Errorf("no %q in the media kit", want)
		}
	}
	if strings.Contains(s, "999.999") || strings.Contains(s, "100.8") {
		t.Error("new, unlisted and live videos must not count in the average")
	}

	// Too few viewers: YouTube sends no audience data.
	html, err = RenderMediaKit(MediaKitData{Creator: c, Days: 90, Lang: "en", Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(html), "too few signed-in viewers") {
		t.Error("no note about the missing audience data")
	}
}

// The real browser of this computer prints the page (skipped without one).
func TestHTMLToPDF(t *testing.T) {
	if testing.Short() || findBrowser() == "" {
		t.Skip("needs Edge or Chrome")
	}
	html := []byte("<!doctype html><html><head><meta charset=utf-8></head><body><h1>Μαρία</h1></body></html>")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	b, err := HTMLToPDF(ctx, html)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(b, []byte("%PDF-")) || len(b) < 500 {
		t.Fatalf("not a PDF: %d bytes", len(b))
	}
	if dir := os.Getenv("KLEOS_KEEP_PDF"); dir != "" {
		_ = os.WriteFile(dir+"/test.pdf", b, 0o600)
	}
}
