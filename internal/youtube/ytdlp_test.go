package youtube

import (
	"context"
	"os/exec"
	"testing"
	"time"
)

func TestParseYtdlp(t *testing.T) {
	data := []byte(`{
		"id": "Kxztsw2NGb4", "title": "Ο Σάκης πήγε για επανέλεγχο!", "description": "full\ndescription",
		"tags": [], "categories": ["Entertainment"], "duration": 84, "view_count": 28045,
		"like_count": 1362, "comment_count": 44, "upload_date": "20260609", "timestamp": 1781024435,
		"channel_id": "UCjBCvQBVTh4XjPwtSMQNcFg", "channel": "Unboxholics",
		"thumbnail": "https://i.ytimg.com/vi/Kxztsw2NGb4/maxresdefault.jpg?sqp=x", "live_status": "not_live",
		"language": "el", "media_type": "short", "webpage_url": "https://www.youtube.com/shorts/Kxztsw2NGb4"
	}`)
	p, err := parseYtdlp(data)
	if err != nil {
		t.Fatal(err)
	}
	v := p.toVideo()
	if !v.IsShort || v.DurationSec != 84 || v.Likes != 1362 || v.Comments != 44 || v.CategoryID != "24" ||
		v.AudioLanguage != "el" || !v.TagsKnown || v.Tags == nil || v.PublishedAt.Year() != 2026 ||
		v.ThumbnailURL != "https://i.ytimg.com/vi/Kxztsw2NGb4/maxresdefault.jpg" || v.ChannelID != "UCjBCvQBVTh4XjPwtSMQNcFg" {
		t.Errorf("video %+v", v)
	}
	noTags, err := parseYtdlp([]byte(`{"id":"BuqjgtOVrLw","title":"x","live_status":"was_live"}`))
	if err != nil || noTags.TagsKnown || !noTags.IsLiveContent {
		t.Errorf("tags unknown / was_live: %+v %v", noTags, err)
	}
	if _, err := parseYtdlp([]byte(`{"title":"no id"}`)); err == nil {
		t.Error("missing id accepted")
	}
	if _, err := parseYtdlp([]byte(`not json`)); err == nil {
		t.Error("garbage accepted")
	}
}

func TestLiveYtdlp(t *testing.T) {
	liveClient(t)
	path, err := exec.LookPath("yt-dlp")
	if err != nil {
		t.Skip("yt-dlp not installed")
	}
	c := New(Config{Mode: "keyless", YtDlpPath: path})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	start := time.Now()
	p, err := c.ytdlpVideo(ctx, "BuqjgtOVrLw")
	if err != nil {
		t.Fatalf("yt-dlp: %v", err)
	}
	t.Logf("yt-dlp in %v: tags=%d desc=%d likes=%d comments=%d", time.Since(start).Round(time.Millisecond), len(p.Keywords), len(p.Description), p.Likes, p.Comments)
	if len(p.Keywords) == 0 || p.Description == "" {
		t.Errorf("yt-dlp returned no tags / description")
	}
}
