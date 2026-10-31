package youtube

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

// Live tests hit the real YouTube (keyless mode). They are opt-in:
//
//	KLEOS_YT_LIVE=1 go test ./internal/youtube/ -run Live -v
//
// and always skipped with -short.
func liveClient(t *testing.T) *Client {
	t.Helper()
	if testing.Short() || os.Getenv("KLEOS_YT_LIVE") != "1" {
		t.Skip("live YouTube test: set KLEOS_YT_LIVE=1 (skipped with -short)")
	}
	return New(Config{Mode: "keyless"})
}

const liveChannel = "UCjBCvQBVTh4XjPwtSMQNcFg" // Unboxholics (Greek gaming / tech)

func TestLiveSearchChannels(t *testing.T) {
	c := liveClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	for _, q := range []string{"μαγειρική", "gaming ελληνικά", "unboxholics"} {
		start := time.Now()
		hits, err := c.SearchChannels(ctx, q, 25)
		if err != nil {
			t.Fatalf("search %q: %v", q, err)
		}
		if len(hits) == 0 {
			t.Fatalf("search %q: no hits", q)
		}
		t.Logf("search %q: %d hits in %v", q, len(hits), time.Since(start).Round(time.Millisecond))
		for _, h := range hits[:min(6, len(hits))] {
			t.Logf("  %s %-32s %-28s subs=%d", h.ChannelID, h.Title, h.Handle, h.Subscribers)
		}
		for _, h := range hits {
			if strings.HasPrefix(h.Handle, "@") && h.Subscribers == 0 && strings.Contains(h.Title, "Unboxholics") && h.ChannelID == liveChannel {
				t.Errorf("subscriber count not parsed for %s", h.Title)
			}
		}
	}
}

func TestLiveResolve(t *testing.T) {
	c := liveClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	inputs := []string{
		"https://www.youtube.com/@Unboxholics",
		"@Unboxholics",
		"Unboxholics",
		"youtube.com/@Unboxholics/videos?si=abc",
		"https://www.youtube.com/channel/UCjBCvQBVTh4XjPwtSMQNcFg/about",
		"UCjBCvQBVTh4XjPwtSMQNcFg",
		"https://www.youtube.com/user/Unboxholics",
		"https://www.youtube.com/watch?v=BuqjgtOVrLw",
		"https://youtu.be/BuqjgtOVrLw?si=x",
		"https://www.youtube.com/shorts/Kxztsw2NGb4",
		"BuqjgtOVrLw",
	}
	for _, in := range inputs {
		id, err := c.ResolveChannel(ctx, in)
		if err != nil {
			t.Errorf("resolve %q: %v", in, err)
			continue
		}
		if id != liveChannel {
			t.Errorf("resolve %q = %s, want %s", in, id, liveChannel)
		}
	}
	// Greek handle, percent-encoded
	id, err := c.ResolveChannel(ctx, "https://www.youtube.com/@%CE%9C%CE%B1%CE%B3%CE%B5%CE%B9%CF%81%CE%B9%CE%BA%CE%AE-%CF%854%CE%B2")
	if err != nil || !IsChannelID(id) {
		t.Errorf("greek handle: %q %v", id, err)
	} else {
		t.Logf("greek handle -> %s", id)
	}
	if _, err := c.ResolveChannel(ctx, "@this-handle-does-not-exist-kleos-zz9"); err == nil {
		t.Errorf("expected not found for a missing handle")
	}
}

func TestLiveGetChannel(t *testing.T) {
	c := liveClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	for _, in := range []string{liveChannel, "@akis_petretzikis"} {
		start := time.Now()
		cr, err := c.GetChannel(ctx, in)
		if err != nil {
			t.Fatalf("GetChannel %s: %v", in, err)
		}
		t.Logf("%s (%s) %s country=%s subs=%d views=%d videos=%d joined=%v in %v",
			cr.Title, cr.Handle, cr.ChannelID, cr.Country, cr.Subscribers, cr.TotalViews, cr.VideoCount,
			cr.JoinedAt, time.Since(start).Round(time.Millisecond))
		t.Logf("  avatar=%s", cr.AvatarURL)
		t.Logf("  banner=%s", truncate(cr.BannerURL, 90))
		t.Logf("  keywords(%d)=%v", len(cr.Keywords), cr.Keywords[:min(6, len(cr.Keywords))])
		t.Logf("  emails=%v", cr.Emails)
		for _, l := range cr.Links {
			t.Logf("  link %-10s %-14s %s", l.Platform, l.Handle, l.URL)
		}
		if cr.Title == "" || cr.Subscribers == 0 || cr.AvatarURL == "" || !strings.HasPrefix(cr.Handle, "@") {
			t.Errorf("incomplete channel: %+v", cr)
		}
	}
}

func TestLiveListVideos(t *testing.T) {
	c := liveClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	start := time.Now()
	calls := 0
	vids, err := c.ListVideos(ctx, liveChannel, ListOptions{Max: 30, Progress: func(done, total int) { calls++ }})
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("ListVideos: %v", err)
	}
	t.Logf("listed %d videos keyless in %v (progress calls %d, keyless requests %d)", len(vids), elapsed.Round(time.Millisecond), calls, c.Usage().KeylessRequests)
	if len(vids) != 30 {
		t.Errorf("got %d videos, want 30", len(vids))
	}
	if elapsed > 15*time.Second {
		t.Errorf("listing 30 videos took %v (target < 15 s)", elapsed)
	}
	tags, desc, likes, comments := 0, 0, 0, 0
	for i, v := range vids {
		if v.TagsKnown {
			tags++
		}
		if len(v.Description) > 100 {
			desc++
		}
		if v.Likes > 0 {
			likes++
		}
		if v.Comments > 0 {
			comments++
		}
		if v.IsShort {
			t.Errorf("short %s listed without IncludeShorts", v.ID)
		}
		if i > 0 && v.PublishedAt.After(vids[i-1].PublishedAt.Add(time.Hour)) {
			t.Errorf("not newest first at %d", i)
		}
		if i < 5 {
			t.Logf("  %s %s %5ds views=%d likes=%d comments=%d tags=%d cat=%s %q", v.ID, v.PublishedAt.Format("2006-01-02"),
				v.DurationSec, v.Views, v.Likes, v.Comments, len(v.Tags), v.CategoryID, truncate(v.Title, 50))
		}
	}
	t.Logf("tagsKnown=%d longDesc=%d likes=%d comments=%d", tags, desc, likes, comments)
	if tags < 28 {
		t.Errorf("only %d/30 videos with tags read", tags)
	}
}

func TestLiveListVideosShorts(t *testing.T) {
	c := liveClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	start := time.Now()
	vids, err := c.ListVideos(ctx, "@akis_petretzikis", ListOptions{Max: 12, IncludeShorts: true, IncludeLive: true, SkipComments: true})
	if err != nil {
		t.Fatalf("ListVideos shorts: %v", err)
	}
	shorts := 0
	for _, v := range vids {
		if v.IsShort {
			shorts++
		}
	}
	t.Logf("%d uploads (%d shorts) incl. shorts+live in %v", len(vids), shorts, time.Since(start).Round(time.Millisecond))
	for _, v := range vids {
		t.Logf("  %s %s short=%v live=%v %4ds %q", v.ID, v.PublishedAt.Format("2006-01-02"), v.IsShort, v.IsLive, v.DurationSec, truncate(v.Title, 50))
	}
	if len(vids) == 0 {
		t.Fatal("no videos")
	}
}

func TestLiveGetVideo(t *testing.T) {
	c := liveClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	for _, tc := range []struct {
		in    string
		short bool
	}{{"https://www.youtube.com/watch?v=BuqjgtOVrLw", false}, {"Kxztsw2NGb4", true}} {
		v, err := c.GetVideo(ctx, tc.in)
		if err != nil {
			t.Fatalf("GetVideo %s: %v", tc.in, err)
		}
		t.Logf("%s short=%v dur=%d views=%d likes=%d comments=%d tags=%d cat=%s thumb=%s", v.ID, v.IsShort, v.DurationSec, v.Views, v.Likes, v.Comments, len(v.Tags), v.CategoryID, v.ThumbnailURL)
		if v.IsShort != tc.short {
			t.Errorf("%s IsShort=%v want %v", v.ID, v.IsShort, tc.short)
		}
		if !v.TagsKnown || v.Title == "" || v.PublishedAt.IsZero() {
			t.Errorf("incomplete video %+v", v)
		}
	}
	if short, err := c.isShortURL(ctx, "Kxztsw2NGb4"); err != nil || !short {
		t.Errorf("isShortURL(short) = %v, %v", short, err)
	}
	if short, err := c.isShortURL(ctx, "BuqjgtOVrLw"); err != nil || short {
		t.Errorf("isShortURL(long) = %v, %v", short, err)
	}
	if _, err := c.GetVideo(ctx, "aaaaaaaaaaa"); err == nil {
		t.Errorf("expected error for a missing video")
	} else {
		t.Logf("missing video: %v", err)
	}
}

func TestLiveTrending(t *testing.T) {
	c := liveClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	start := time.Now()
	hits, err := c.TrendingChannels(ctx, 25)
	if err != nil {
		t.Fatalf("TrendingChannels: %v", err)
	}
	t.Logf("%d trending channels in %v", len(hits), time.Since(start).Round(time.Millisecond))
	for _, h := range hits[:min(15, len(hits))] {
		t.Logf("  %s %-34s %-24s %s subs=%d hits=%d", h.ChannelID, truncate(h.Title, 34), h.Handle, h.Country, h.Subscribers, h.Hits)
	}
}

func TestLiveRSS(t *testing.T) {
	c := liveClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	items, err := c.rssItems(ctx, liveChannel)
	if err != nil || len(items) == 0 {
		t.Fatalf("rss: %d %v", len(items), err)
	}
	t.Logf("rss: %d items, first %s %q", len(items), items[0].ID, items[0].Title)
}

func TestLiveSearchRank(t *testing.T) {
	c := liveClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	rank, err := c.SearchRank(ctx, "rick astley never gonna give you up", "dQw4w9WgXcQ", 50)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("rank of the official video: %d", rank)
	if rank < 1 || rank > 5 {
		t.Fatalf("the official video must be near the top, got %d", rank)
	}
	none, err := c.SearchRank(ctx, "rick astley never gonna give you up", "AAAAAAAAAAA", 30)
	if err != nil || none != 0 {
		t.Fatalf("a video that is not there: %d %v", none, err)
	}
}
