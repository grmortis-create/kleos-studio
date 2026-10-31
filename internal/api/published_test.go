package api_test

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"testing"

	"kleos/internal/model"
)

// After a publish the studio shows the new text and picture at once and
// scores them, without waiting for YouTube (no network in this test).
func TestApplyPublishedUpdatesAtOnce(t *testing.T) {
	_, svc := newServer(t)
	ctx := t.Context()
	cr := &model.Creator{ChannelID: "UCabcdefghijklmnopqrstuv", Title: "Test", Tracked: true}
	if err := svc.Store.SaveCreator(ctx, cr); err != nil {
		t.Fatal(err)
	}
	v := &model.Video{ID: "Publish0001", CreatorID: cr.ID, ChannelID: cr.ChannelID, Title: "Old title", Description: "Old",
		ThumbReview: &model.ThumbReview{Score: 3}}
	if err := svc.Store.SaveVideo(ctx, v); err != nil {
		t.Fatal(err)
	}

	img := image.NewRGBA(image.Rect(0, 0, 1280, 720))
	for x := 0; x < 1280; x++ {
		for y := 0; y < 720; y++ {
			img.Set(x, y, color.RGBA{R: uint8(x / 6), G: 60, B: uint8(y / 3), A: 255})
		}
	}
	var b bytes.Buffer
	_ = jpeg.Encode(&b, img, &jpeg.Options{Quality: 90})

	title := "New title that is much better"
	got, err := svc.Audit.ApplyPublished(ctx, v.ID, &title, nil, []string{"a", "b"}, b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != title || got.Description != "Old" || len(got.Tags) != 2 || !got.TagsKnown {
		t.Fatalf("text not applied: %+v", got)
	}
	if got.Thumb == nil || got.Thumb.Variant != "maxres" || !got.Thumb.CustomLikely || got.Thumb.Width != 1280 {
		t.Fatalf("thumbnail not measured from the uploaded image: %+v", got.Thumb)
	}
	if got.ThumbReview != nil {
		t.Fatal("the AI review of the old picture must be dropped")
	}
	if got.Scores == nil || got.Scores.Overall <= 0 {
		t.Fatalf("the video must be scored again: %+v", got.Scores)
	}
	// The studio's copy of the thumbnail is the uploaded image.
	cached, err := svc.Audit.Thumbs().CachedImage(ctx, v.ID)
	if err != nil || !bytes.Equal(cached, b.Bytes()) {
		t.Fatalf("cached thumbnail is not the uploaded one (err %v)", err)
	}
}
