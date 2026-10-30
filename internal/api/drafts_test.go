package api_test

import (
	"strings"
	"testing"

	"kleos/internal/model"
)

// The pre-publish endpoints without network: input checks, an empty drafts
// list and a clear error when the channel is not connected.
func TestPrepublishEndpoints(t *testing.T) {
	ts, svc := newServer(t)
	c := ts.Client()
	if code, body := call(t, c, "POST", ts.URL+"/api/videos/import", map[string]any{"url": "not a link"}); code != 400 {
		t.Fatalf("import bad link = %d %s", code, body)
	}
	if code, body := call(t, c, "GET", ts.URL+"/api/youtube/drafts", nil); code != 200 || strings.TrimSpace(string(body)) != "[]" {
		t.Fatalf("drafts = %d %s", code, body)
	}
	if code, _ := call(t, c, "POST", ts.URL+"/api/videos/Missing0001/visibility", map[string]any{"privacy": "public"}); code != 404 {
		t.Fatalf("visibility of an unknown video = %d, want 404", code)
	}

	cr := &model.Creator{ChannelID: "UCabcdefghijklmnopqrstuv", Title: "Test", Tracked: true}
	if err := svc.Store.SaveCreator(t.Context(), cr); err != nil {
		t.Fatal(err)
	}
	v := &model.Video{ID: "Unlisted001", CreatorID: cr.ID, ChannelID: cr.ChannelID, Title: "Draft", Privacy: "unlisted"}
	if err := svc.Store.SaveVideo(t.Context(), v); err != nil {
		t.Fatal(err)
	}
	code, body := call(t, c, "POST", ts.URL+"/api/videos/Unlisted001/visibility", map[string]any{"privacy": "public"})
	if code != 400 || !strings.Contains(string(body), "Settings → Publishing") {
		t.Fatalf("visibility without a connected channel = %d %s", code, body)
	}
	got, err := svc.Store.GetVideo(t.Context(), "Unlisted001")
	if err != nil || got.Privacy != "unlisted" {
		t.Fatalf("stored privacy %v %v", got, err)
	}
}
