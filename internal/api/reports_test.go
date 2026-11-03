package api_test

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"

	"kleos/internal/model"
)

// The old video list follows the agreement, and the results report shows the
// real numbers before and after a published change.
func TestRevivalAndResultsReport(t *testing.T) {
	ts, svc := newServer(t)
	c := ts.Client()
	ctx := t.Context()
	cr := &model.Creator{ChannelID: "UCabcdefghijklmnopqrstuv", Title: "Maria", Tracked: true, Language: "el"}
	if err := svc.Store.SaveCreator(ctx, cr); err != nil {
		t.Fatal(err)
	}
	id := strconv.FormatInt(cr.ID, 10)

	// Without a connection the reports refuse, with a clear reason.
	for _, path := range []string{"/results?month=2026-10", "/media-kit"} {
		code, body := call(t, c, "GET", ts.URL+"/api/creators/"+id+path, nil)
		if code != 400 || !strings.Contains(string(body), "connect the channel") {
			t.Fatalf("%s = %d %s", path, code, body)
		}
	}

	const last = "2026-10-31"
	end, _ := time.Parse("2006-01-02", last)
	old := end.AddDate(0, -8, 0)
	var rows []model.VideoDay
	day := func(id string, d int, impr int64, ctr float64) {
		im, cc, v := impr, ctr, int64(float64(impr)*ctr)
		rows = append(rows, model.VideoDay{VideoID: id, Day: end.AddDate(0, 0, -d).Format("2006-01-02"), Impressions: &im, CTR: &cc, Views: &v})
	}
	for _, v := range []string{"Healthy0001", "Healthy0002", "Healthy0003", "OldVideo001", "Changed0001"} {
		if err := svc.Store.SaveVideo(ctx, &model.Video{ID: v, CreatorID: cr.ID, ChannelID: cr.ChannelID, Title: "Video " + v, PublishedAt: old, Privacy: "public"}); err != nil {
			t.Fatal(err)
		}
	}
	for d := 0; d < 60; d++ {
		day("Healthy0001", d, 200, 0.06)
		day("Healthy0002", d, 200, 0.06)
		day("Healthy0003", d, 200, 0.06)
		// 5 % is not low enough for the 7-day alerts, but it is for a revival.
		day("OldVideo001", d, 100, 0.05)
		if d < 20 {
			day("Changed0001", d, 300, 0.09)
		} else {
			day("Changed0001", d, 300, 0.03)
		}
	}
	if err := svc.Store.UpsertVideoDays(ctx, rows); err != nil {
		t.Fatal(err)
	}
	acc := &model.YouTubeAccount{ChannelID: cr.ChannelID, ChannelName: "Maria TV", Analytics: true, SyncedThrough: last,
		Scopes: "https://www.googleapis.com/auth/yt-analytics.readonly"}
	if err := svc.Store.SaveYouTubeAccount(ctx, acc, `{"accessToken":"x"}`); err != nil {
		t.Fatal(err)
	}
	ch := &model.Change{VideoID: "Changed0001", CreatorID: cr.ID, Field: "title", OldValue: "Παλιός τίτλος", NewValue: "Νέος τίτλος", Published: true, At: end.AddDate(0, 0, -20)}
	if err := svc.Store.AddChange(ctx, ch); err != nil {
		t.Fatal(err)
	}

	type alertsOut struct {
		Alerts []model.Alert `json:"alerts"`
		Open   int           `json:"open"`
	}
	read := func() alertsOut {
		t.Helper()
		_, body := call(t, c, "GET", ts.URL+"/api/alerts", nil)
		var out alertsOut
		if err := json.Unmarshal(body, &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	find := func(out alertsOut) *model.Alert {
		for i := range out.Alerts {
			if out.Alerts[i].Kind == model.AlertRevival {
				return &out.Alerts[i]
			}
		}
		return nil
	}
	got := read()
	a := find(got)
	if a == nil || a.VideoID != "OldVideo001" || a.Action != model.ActionFixThumbnail || a.AgeDays < 200 || a.ExtraClicks <= 0 {
		t.Fatalf("revival %+v in %+v", a, got)
	}
	if !strings.Contains(a.Message, "Γεια σου Maria") || !strings.Contains(a.Message, "2800") {
		t.Fatalf("message %q", a.Message)
	}
	if got.Open != 0 {
		t.Fatalf("an old video must not raise the urgent counter: %d", got.Open)
	}

	// With no title or thumbnail in the agreement, the creator gets the message.
	call(t, c, "PATCH", ts.URL+"/api/creators/"+id, map[string]any{"agreement": map[string]any{"fields": []string{"tags"}, "thumbAlerts": true}})
	if a := find(read()); a == nil || a.Action != model.ActionTellCreator {
		t.Fatalf("with the agreement: %+v", a)
	}
	call(t, c, "PATCH", ts.URL+"/api/creators/"+id, map[string]any{"agreement": map[string]any{"all": true}})

	// The results report: the change of 11 Oct is 20 days old, so the 7-day
	// result is the newest finished one.
	code, body := call(t, c, "GET", ts.URL+"/api/creators/"+id+"/results?month=2026-10&lang=el", nil)
	s := string(body)
	if code != 200 {
		t.Fatalf("results = %d %s", code, s)
	}
	for _, want := range []string{"Οκτώβριος 2026", "Maria", "Video Changed0001", "Νέος τίτλος", "Παλιός τίτλος", "CTR 3,0% → 9,0%", "Βελτιώθηκε", "Video OldVideo001"} {
		if !strings.Contains(s, want) {
			t.Errorf("no %q in the results report", want)
		}
	}
	// A month without data has a clear reason.
	code, body = call(t, c, "GET", ts.URL+"/api/creators/"+id+"/results?month=2027-01", nil)
	if code != 400 || !strings.Contains(string(body), "newest data is from "+last) {
		t.Fatalf("future month = %d %s", code, body)
	}

	// The retention endpoint of a channel that is not connected returns no curve.
	if err := svc.Store.SaveVideo(ctx, &model.Video{ID: "Other000001", CreatorID: cr.ID, ChannelID: "UCother", Title: "x"}); err != nil {
		t.Fatal(err)
	}
	code, body = call(t, c, "GET", ts.URL+"/api/videos/Other000001/retention", nil)
	if code != 200 || strings.Contains(string(body), "points") {
		t.Fatalf("retention = %d %s", code, body)
	}
}
