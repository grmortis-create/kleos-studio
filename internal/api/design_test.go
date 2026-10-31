package api_test

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"kleos/internal/model"
)

// The AI review of an uploaded design: a bad image is refused before any
// job starts; a good one starts the review job.
func TestDesignReviewImage(t *testing.T) {
	ts, svc := newServer(t)
	c := ts.Client()
	cr := &model.Creator{ChannelID: "UCabcdefghijklmnopqrstuv", Title: "Test", Tracked: true}
	if err := svc.Store.SaveCreator(t.Context(), cr); err != nil {
		t.Fatal(err)
	}
	if err := svc.Store.SaveVideo(t.Context(), &model.Video{ID: "Design00001", CreatorID: cr.ID, ChannelID: cr.ChannelID, Title: "A video"}); err != nil {
		t.Fatal(err)
	}
	// A provider id that does not exist: the job fails on its own, no network.
	targets := []map[string]string{{"provider": "no-such-provider"}}

	code, body := call(t, c, "POST", ts.URL+"/api/ai/generate", map[string]any{"task": "thumbnail", "videoId": "Design00001", "targets": targets, "image": "data:image/png;base64,!!!"})
	if code != 400 || !strings.Contains(string(body), "design image is not valid") {
		t.Fatalf("bad image = %d %s", code, body)
	}

	img := image.NewRGBA(image.Rect(0, 0, 160, 90))
	for x := 0; x < 160; x++ {
		for y := 0; y < 90; y++ {
			img.Set(x, y, color.RGBA{R: uint8(x), G: 40, B: uint8(y * 2), A: 255})
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	good := "data:image/png;base64," + base64.StdEncoding.EncodeToString(b.Bytes())
	code, body = call(t, c, "POST", ts.URL+"/api/ai/generate", map[string]any{"task": "thumbnail", "videoId": "Design00001", "targets": targets, "image": good})
	if code != 200 || !strings.Contains(string(body), `"type":"ai"`) {
		t.Fatalf("good image = %d %s", code, body)
	}
}
