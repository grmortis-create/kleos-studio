package api_test

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"

	"kleos/internal/model"
)

// The agreement limits what may be published, and decides the alert action.
func TestAgreementAndAlerts(t *testing.T) {
	ts, svc := newServer(t)
	c := ts.Client()
	ctx := t.Context()
	cr := &model.Creator{ChannelID: "UCabcdefghijklmnopqrstuv", Title: "Maria", Tracked: true, Language: "el"}
	if err := svc.Store.SaveCreator(ctx, cr); err != nil {
		t.Fatal(err)
	}
	id := strconv.FormatInt(cr.ID, 10)

	// Agreement: tags + description, thumbnail CTR info only.
	code, body := call(t, c, "PATCH", ts.URL+"/api/creators/"+id, map[string]any{"agreement": map[string]any{"fields": []string{"tags", "description", "bogus"}, "thumbAlerts": true, "note": "only metadata"}})
	if code != 200 {
		t.Fatalf("patch = %d %s", code, body)
	}
	got, _ := svc.Store.GetCreator(ctx, cr.ID)
	if got.Agreement == nil || len(got.Agreement.Fields) != 2 || !got.Agreement.ThumbAlerts || got.Agreement.Allows("thumbnail") {
		t.Fatalf("agreement %+v", got.Agreement)
	}

	// Videos and the real data: two healthy, one with a CTR drop.
	last := "2026-10-28"
	end, _ := time.Parse("2006-01-02", last)
	var rows []model.VideoDay
	day := func(id string, d int, impr int64, ctr float64) {
		im, cc := impr, ctr
		rows = append(rows, model.VideoDay{VideoID: id, Day: end.AddDate(0, 0, -d).Format("2006-01-02"), Impressions: &im, CTR: &cc})
	}
	for _, v := range []string{"Healthy0001", "Healthy0002", "Dropped0001"} {
		if err := svc.Store.SaveVideo(ctx, &model.Video{ID: v, CreatorID: cr.ID, ChannelID: cr.ChannelID, Title: "Video " + v}); err != nil {
			t.Fatal(err)
		}
	}
	for d := 0; d < 35; d++ {
		day("Healthy0001", d, 200, 0.06)
		day("Healthy0002", d, 150, 0.065)
		if d < 7 {
			day("Dropped0001", d, 100, 0.02)
		} else {
			day("Dropped0001", d, 100, 0.07)
		}
	}
	if err := svc.Store.UpsertVideoDays(ctx, rows); err != nil {
		t.Fatal(err)
	}
	acc := &model.YouTubeAccount{ChannelID: cr.ChannelID, ChannelName: "Maria TV", Analytics: true, SyncedThrough: last}
	if err := svc.Store.SaveYouTubeAccount(ctx, acc, `{"accessToken":"x"}`); err != nil {
		t.Fatal(err)
	}

	_, body = call(t, c, "GET", ts.URL+"/api/alerts", nil)
	var out struct {
		Alerts   []model.Alert `json:"alerts"`
		Open     int           `json:"open"`
		Channels []struct {
			HasReach bool `json:"hasReach"`
		} `json:"channels"`
	}
	_ = json.Unmarshal(body, &out)
	if out.Open != 1 || len(out.Alerts) != 1 || len(out.Channels) != 1 || !out.Channels[0].HasReach {
		t.Fatalf("alerts %s", body)
	}
	a := out.Alerts[0]
	if a.VideoID != "Dropped0001" || a.Kind != model.AlertCTRDrop || a.Action != model.ActionTellCreator || !strings.Contains(a.Message, "Γεια σου Maria") || !strings.Contains(a.Message, "2,0%") {
		t.Fatalf("alert %+v", a)
	}

	// Done: the alert stays closed (14 days by default).
	if code, body := call(t, c, "POST", ts.URL+"/api/alerts/status", map[string]any{"id": a.ID, "status": "done"}); code != 200 {
		t.Fatalf("status = %d %s", code, body)
	}
	_, body = call(t, c, "GET", ts.URL+"/api/alerts", nil)
	_ = json.Unmarshal(body, &out)
	if out.Open != 0 || out.Alerts[0].Status != "done" {
		t.Fatalf("after done: %s", body)
	}

	// Publishing a thumbnail is outside the agreement: refused before YouTube.
	code, body = call(t, c, "POST", ts.URL+"/api/videos/Dropped0001/publish", map[string]any{"image": "generated/x.jpg", "publish": true})
	if code != 400 || !strings.Contains(string(body), "agreement with Maria does not include thumbnail") {
		t.Fatalf("publish thumbnail = %d %s", code, body)
	}
	// Back to "everything": the action becomes "fix the thumbnail".
	call(t, c, "PATCH", ts.URL+"/api/creators/"+id, map[string]any{"agreement": map[string]any{"all": true}})
	call(t, c, "POST", ts.URL+"/api/alerts/status", map[string]any{"id": a.ID, "status": "open"})
	_, body = call(t, c, "GET", ts.URL+"/api/alerts", nil)
	_ = json.Unmarshal(body, &out)
	if out.Alerts[0].Action != model.ActionFixThumbnail || out.Alerts[0].Status != "open" {
		t.Fatalf("after all: %+v", out.Alerts[0])
	}
}
