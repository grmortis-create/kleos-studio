package api_test

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"kleos/internal/model"
)

// A Studio export fills "Stayed to watch" of the channel's own Shorts only.
func TestStudioStatsImport(t *testing.T) {
	ts, svc := newServer(t)
	ctx := t.Context()
	cr := &model.Creator{ChannelID: "UCabcdefghijklmnopqrstuv", Title: "Test", Tracked: true}
	if err := svc.Store.SaveCreator(ctx, cr); err != nil {
		t.Fatal(err)
	}
	if err := svc.Store.SaveVideo(ctx, &model.Video{ID: "-TestShort1", CreatorID: cr.ID, ChannelID: cr.ChannelID, Title: "Cats", IsShort: true}); err != nil {
		t.Fatal(err)
	}
	if err := svc.Store.SaveYouTubeAccount(ctx, &model.YouTubeAccount{ChannelID: cr.ChannelID, ChannelName: "Test",
		Scopes: "https://www.googleapis.com/auth/yt-analytics.readonly"}, "{}"); err != nil {
		t.Fatal(err)
	}
	views := int64(10)
	if err := svc.Store.UpsertVideoDays(ctx, []model.VideoDay{{VideoID: "-TestShort1", Day: time.Now().UTC().AddDate(0, 0, -2).Format("2006-01-02"), Views: &views}}); err != nil {
		t.Fatal(err)
	}
	base := ts.URL + "/api/creators/" + strconv.FormatInt(cr.ID, 10)
	send := func(csv string) (int, string) {
		resp, err := ts.Client().Post(base+"/studio-stats", "application/octet-stream", strings.NewReader(csv))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	const head = "Content,Video title,Views,Stayed to watch (%)\n"
	if code, b := send(head + "OTHERvideo1,x,5,50\n"); code != http.StatusBadRequest {
		t.Fatalf("other channel accepted: %d %s", code, b)
	}
	if code, b := send(head + "Total,,15,60.5\n -TestShort1,Cats,10,75.25\nOTHERvideo1,x,5,50\n"); code != 200 || !strings.Contains(b, `"videos":1`) || !strings.Contains(b, `"skipped":1`) {
		t.Fatalf("import: %d %s", code, b)
	}
	_, body := call(t, ts.Client(), "GET", base+"/performance?days=28", nil)
	var p struct {
		Stayed struct{ Stayed float64 }
		Videos []struct{ Stayed *float64 }
	}
	if err := json.Unmarshal(body, &p); err != nil || p.Stayed.Stayed != 60.5 || len(p.Videos) != 1 || p.Videos[0].Stayed == nil || *p.Videos[0].Stayed != 75.25 {
		t.Fatalf("performance: %v %s", err, body)
	}
}
