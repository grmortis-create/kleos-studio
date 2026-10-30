package youtube

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"kleos/internal/model"
)

// Offline tests of keyless mode: recorded (trimmed) InnerTube responses served
// by fakeYouTube.

func TestParseChannelPageFixture(t *testing.T) {
	resp := loadJSON[map[string]any](t, "testdata/browse_channel_videos.json")
	p, err := parseChannelPage(resp, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if p.ChannelID != fakeChannel || p.Title != "Unboxholics" || p.Handle != "@Unboxholics" {
		t.Errorf("identity: %+v", p)
	}
	if p.Subscribers != 1_130_000 || p.VideoCount != 1600 {
		t.Errorf("header counts: subs=%d videos=%d", p.Subscribers, p.VideoCount)
	}
	if !strings.Contains(p.AvatarURL, "=s900") || !strings.Contains(p.BannerURL, "yt3.googleusercontent.com") {
		t.Errorf("images: %q %q", p.AvatarURL, p.BannerURL)
	}
	if len(p.Keywords) < 10 || !containsStr(p.Keywords, "sakis karpas") {
		t.Errorf("keywords: %q", p.Keywords)
	}
	if p.Selected != tabVideos || p.Tabs[tabShorts] == "" || p.Tabs[tabVideos] == "" {
		t.Errorf("tabs: selected=%q %v", p.Selected, p.Tabs)
	}
	if p.AboutToken == "" || p.Next == "" {
		t.Errorf("tokens: about=%q next=%q", p.AboutToken, p.Next)
	}
	if len(p.Items) != 3 {
		t.Fatalf("items: %d", len(p.Items))
	}
	it := p.Items[0]
	if it.ID != "BuqjgtOVrLw" || it.DurationSec != 11107 || it.Views != 206_000 || it.Published.IsZero() || it.Title == "" {
		t.Errorf("first item: %+v", it)
	}
}

func TestParseChannelPageNotFound(t *testing.T) {
	_, err := parseChannelPage(map[string]any{"alerts": []any{map[string]any{"alertRenderer": map[string]any{"text": map[string]any{"simpleText": "This channel does not exist."}}}}}, time.Now())
	if !errors.Is(err, ErrNotFound) || !strings.Contains(err.Error(), "does not exist") {
		t.Errorf("err = %v", err)
	}
}

func TestParseAboutFixture(t *testing.T) {
	a := parseAbout(loadJSON[map[string]any](t, "testdata/browse_about.json"))
	if a == nil {
		t.Fatal("no about")
	}
	if a.Country != "GR" || a.Subscribers != 1_130_000 || a.Views != 529_741_743 || a.VideoCount != 1678 {
		t.Errorf("about counts: %+v", a)
	}
	if a.Joined == nil || a.Joined.Year() != 2012 || a.Handle != "@Unboxholics" || a.ChannelID != fakeChannel {
		t.Errorf("about identity: %+v", a)
	}
	if !strings.HasPrefix(a.Description, "TIME WELL WASTED.") {
		t.Errorf("description %q", a.Description)
	}
	want := map[string]string{model.PlatInstagram: "unboxholics", model.PlatTikTok: "unboxholics", model.PlatX: "unboxholics", model.PlatFacebook: "Unboxholics"}
	got := map[string]string{}
	for _, l := range a.Links {
		if l.Source != "about" || !strings.HasPrefix(l.URL, "http") || strings.Contains(l.URL, "youtube.com/redirect") {
			t.Errorf("bad link %+v", l)
		}
		got[l.Platform] = l.Handle
	}
	for p, h := range want {
		if got[p] != h {
			t.Errorf("link %s handle %q, want %q (all: %+v)", p, got[p], h, a.Links)
		}
	}
	if _, ok := got[model.PlatWebsite]; !ok {
		t.Errorf("website link missing: %+v", a.Links)
	}
}

func TestParsePlayerFixtures(t *testing.T) {
	p := parsePlayer(loadJSON[map[string]any](t, "testdata/player.json"))
	if p == nil {
		t.Fatal("nil player")
	}
	if p.ID != "BuqjgtOVrLw" || p.ChannelID != fakeChannel || p.Length != 11107 || p.Views != 206630 || p.Likes != 5651 || !p.LikesKnown {
		t.Errorf("player basics: %+v", p)
	}
	if !p.TagsKnown || len(p.Keywords) != 22 || p.Keywords[0] != "unboxholics" {
		t.Errorf("tags: %v", p.Keywords)
	}
	if !strings.Contains(p.Description, "Instagram ►") || !strings.Contains(p.Description, "TIME WELL WASTED.") {
		t.Errorf("description not full: %q", p.Description)
	}
	if p.Category != "Entertainment" || p.Published.IsZero() || p.Thumb != "https://i.ytimg.com/vi/BuqjgtOVrLw/maxresdefault.jpg" {
		t.Errorf("microformat: cat=%q pub=%v thumb=%q", p.Category, p.Published, p.Thumb)
	}
	v := p.toVideo()
	if v.IsShort || v.IsLive || v.CategoryID != "24" || v.ThumbnailURL == "" || !v.TagsKnown {
		t.Errorf("video: %+v", v)
	}

	s := parsePlayer(loadJSON[map[string]any](t, "testdata/player_short.json"))
	if s == nil {
		t.Fatal("nil short player")
	}
	sv := s.toVideo()
	if !sv.IsShort || sv.DurationSec != 84 || !sv.TagsKnown || len(sv.Tags) != 0 || sv.Tags == nil {
		t.Errorf("short video: short=%v dur=%d tags=%#v", sv.IsShort, sv.DurationSec, sv.Tags)
	}
	if v.Privacy != "public" {
		t.Errorf("privacy %q, want public", v.Privacy)
	}
	// An unlisted video reads from its link and keeps its visibility.
	raw := loadJSON[map[string]any](t, "testdata/player.json")
	mf := raw["microformat"].(map[string]any)["playerMicroformatRenderer"].(map[string]any)
	mf["isUnlisted"] = true
	if uv := parsePlayer(raw).toVideo(); uv.Privacy != "unlisted" {
		t.Errorf("unlisted privacy %q", uv.Privacy)
	}
	if parsePlayer(map[string]any{"playabilityStatus": map[string]any{"status": "ERROR"}}) != nil {
		t.Error("player without videoDetails must be nil")
	}
}

func TestParseNextFixture(t *testing.T) {
	next := loadJSON[map[string]any](t, "testdata/next.json")
	if n, ok := parseCommentCount(next); !ok || n != 182 {
		t.Errorf("comments = %d %v", n, ok)
	}
	if n, ok := parseLikeCount(next); !ok || n < 5000 {
		t.Errorf("likes = %d %v", n, ok)
	}
	if _, ok := parseCommentCount(map[string]any{}); ok {
		t.Error("comment count from empty response")
	}
}

func TestParseSearchFixtures(t *testing.T) {
	resp := loadJSON[map[string]any](t, "testdata/search_channels.json")
	var hits []ChannelHit
	for _, cr := range findAll(resp, "channelRenderer") {
		if h, ok := parseChannelRenderer(asMap(cr), "q"); ok {
			hits = append(hits, h)
		}
	}
	if len(hits) != 4 {
		t.Fatalf("hits: %d", len(hits))
	}
	if hits[0].Title != "WILDERNESS COOKING" || hits[0].Subscribers != 7_220_000 || hits[0].Handle != "@WILDERNESSCOOKING" || !strings.HasPrefix(hits[0].AvatarURL, "https://") {
		t.Errorf("hit 0: %+v", hits[0])
	}
	if hits[3].Handle != "@Μαγειρική-υ4β" || hits[3].Subscribers != 3 {
		t.Errorf("greek hit: %+v", hits[3])
	}
	// legacy layout: subscriberCountText holds the count, videoCountText the videos
	legacy := map[string]any{
		"channelId":           fakeChannel,
		"title":               map[string]any{"simpleText": "X"},
		"subscriberCountText": map[string]any{"simpleText": "1.2M subscribers"},
		"videoCountText":      map[string]any{"runs": []any{map[string]any{"text": "1,678"}, map[string]any{"text": " videos"}}},
		"navigationEndpoint":  map[string]any{"browseEndpoint": map[string]any{"canonicalBaseUrl": "/@X"}},
	}
	if h, _ := parseChannelRenderer(legacy, ""); h.Subscribers != 1_200_000 || h.VideoCount != 1678 || h.Handle != "@X" {
		t.Errorf("legacy layout: %+v", h)
	}

	week := loadJSON[map[string]any](t, "testdata/search_videos_week.json")
	items := collectVideoItems(week["contents"], time.Now())
	if len(items) != 4 {
		t.Fatalf("week items: %d", len(items))
	}
	for _, it := range items {
		if !IsChannelID(it.ChannelID) || it.ChannelName == "" || it.Views == 0 {
			t.Errorf("week item: %+v", it)
		}
	}
}

func TestKeylessGetChannel(t *testing.T) {
	newFake(t)
	c := New(Config{Mode: "keyless"})
	ctx := context.Background()
	cr, err := c.GetChannel(ctx, "https://www.youtube.com/@Unboxholics/videos")
	if err != nil {
		t.Fatal(err)
	}
	if cr.ChannelID != fakeChannel || cr.Handle != "@Unboxholics" || cr.Title != "Unboxholics" || cr.Country != "GR" {
		t.Errorf("identity %+v", cr)
	}
	if cr.Subscribers != 1_130_000 || cr.TotalViews != 529_741_743 || cr.VideoCount != 1678 || cr.JoinedAt == nil {
		t.Errorf("stats %+v", cr)
	}
	if len(cr.Links) < 5 || cr.Emails == nil || cr.Keywords == nil || cr.BannerURL == "" || cr.AvatarURL == "" {
		t.Errorf("details %+v", cr)
	}
	if c.Mode() != "keyless" || c.Usage().Mode != "keyless" || c.Usage().UnitsToday != 0 {
		t.Errorf("usage %+v", c.Usage())
	}
	if _, err := c.GetChannel(ctx, "UCnonexistent0000000000A"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing channel: %v", err)
	}
	if _, err := c.GetChannel(ctx, "not a channel ???"); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("bad input: %v", err)
	}
}

func TestKeylessResolve(t *testing.T) {
	f := newFake(t)
	c := New(Config{})
	ctx := context.Background()
	for _, in := range []string{
		"https://www.youtube.com/@Unboxholics", "@Unboxholics", "Unboxholics", "youtube.com/user/Unboxholics/videos",
		"https://www.youtube.com/watch?v=BuqjgtOVrLw", "https://youtu.be/BuqjgtOVrLw", fakeChannel,
	} {
		id, err := c.ResolveChannel(ctx, in)
		if err != nil || id != fakeChannel {
			t.Errorf("resolve %q = %q, %v", in, id, err)
		}
	}
	if id, err := c.ResolveChannel(ctx, "https://www.youtube.com/@%CE%9C%CE%B1%CE%B3%CE%B5%CE%B9%CF%81%CE%B9%CE%BA%CE%AE-%CF%854%CE%B2"); err != nil || id != fakeGreekID {
		t.Errorf("greek handle = %q, %v", id, err)
	}
	if _, err := c.ResolveChannel(ctx, "@nobody-here"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing handle: %v", err)
	}
	// cached: a second resolve does not hit the network
	before := f.count("it:navigation/resolve_url")
	_, _ = c.ResolveChannel(ctx, "@Unboxholics")
	if f.count("it:navigation/resolve_url") != before {
		t.Error("resolve not cached")
	}
}

func TestKeylessListVideos(t *testing.T) {
	f := newFake(t)
	c := New(Config{Mode: "keyless"})
	var calls, lastDone, lastTotal int32
	vids, err := c.ListVideos(context.Background(), fakeChannel, ListOptions{Max: 4, Progress: func(d, tot int) {
		atomic.AddInt32(&calls, 1)
		atomic.StoreInt32(&lastDone, int32(d))
		atomic.StoreInt32(&lastTotal, int32(tot))
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(vids) != 4 {
		t.Fatalf("got %d videos", len(vids))
	}
	for i, v := range vids {
		if !v.TagsKnown || len(v.Tags) == 0 || v.Description == "" || v.Comments != 182 || v.Likes != 5651 || v.IsShort || v.ChannelID != fakeChannel {
			t.Errorf("video %d: %+v", i, v)
		}
		if i > 0 && v.PublishedAt.After(vids[i-1].PublishedAt) {
			t.Errorf("not newest first at %d", i)
		}
	}
	if f.count("it:browse") != 2 { // tab + one continuation
		t.Errorf("browse calls = %d", f.count("it:browse"))
	}
	if f.count("it:next") != 4 {
		t.Errorf("next calls = %d (want one per returned video)", f.count("it:next"))
	}
	if calls == 0 || lastDone != lastTotal {
		t.Errorf("progress calls=%d last=%d/%d", calls, lastDone, lastTotal)
	}

	// SkipComments: no /next
	f2 := newFake(t)
	c2 := New(Config{Mode: "keyless"})
	if _, err := c2.ListVideos(context.Background(), fakeChannel, ListOptions{Max: 2, SkipComments: true}); err != nil {
		t.Fatal(err)
	}
	if f2.count("it:next") != 0 {
		t.Errorf("next called with SkipComments")
	}
}

func TestKeylessListVideosWithShorts(t *testing.T) {
	newFake(t)
	c := New(Config{Mode: "keyless"})
	vids, err := c.ListVideos(context.Background(), fakeChannel, ListOptions{Max: 6, IncludeShorts: true, SkipComments: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(vids) != 6 {
		t.Fatalf("got %d", len(vids))
	}
	shorts := 0
	for i, v := range vids {
		if v.IsShort {
			shorts++
		}
		if i > 0 && v.PublishedAt.After(vids[i-1].PublishedAt) {
			t.Errorf("merged list not sorted at %d", i)
		}
	}
	if shorts == 0 || shorts == len(vids) {
		t.Errorf("expected a mix of shorts and videos, got %d shorts", shorts)
	}
}

func TestKeylessListVideosShortsOnly(t *testing.T) {
	newFake(t)
	c := New(Config{Mode: "keyless"})
	vids, err := c.ListVideos(context.Background(), fakeChannel, ListOptions{Max: 6, ShortsOnly: true, SkipComments: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(vids) == 0 {
		t.Fatal("expected Shorts")
	}
	for _, v := range vids {
		if !v.IsShort {
			t.Errorf("%s is not a Short", v.ID)
		}
	}
}

func TestKeylessRSSFallback(t *testing.T) {
	f := newFake(t)
	c := New(Config{Mode: "keyless"})
	vids, err := c.ListVideos(context.Background(), fakeBrokenID, ListOptions{Max: 10, SkipComments: true})
	if err != nil {
		t.Fatal(err)
	}
	if f.count("rss") != 1 {
		t.Errorf("rss not used")
	}
	if len(vids) != 2 { // 3 feed entries, one of them a Short
		t.Errorf("got %d videos from rss", len(vids))
	}
}

func TestKeylessGetVideo(t *testing.T) {
	f := newFake(t)
	c := New(Config{Mode: "keyless"})
	ctx := context.Background()
	v, err := c.GetVideo(ctx, "https://www.youtube.com/shorts/Kxztsw2NGb4")
	if err != nil || !v.IsShort || v.DurationSec != 84 {
		t.Fatalf("short: %+v %v", v, err)
	}
	v, err = c.GetVideo(ctx, "BuqjgtOVrLw")
	if err != nil || v.IsShort || v.Comments != 182 || len(v.Tags) != 22 {
		t.Fatalf("video: %+v %v", v, err)
	}
	if f.count("shorts-check") != 0 {
		t.Error("canonical URL should make the /shorts/ check unnecessary")
	}
	if _, err := c.GetVideo(ctx, "aaaaaaaaaaa"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing video: %v", err)
	}
	if _, err := c.GetVideo(ctx, "nope"); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("bad id: %v", err)
	}
	// player endpoint without details -> watch page fallback
	v, err = c.GetVideo(ctx, "WatchOnly01")
	if err != nil || v.ID != "WatchOnly01" || !v.TagsKnown || v.Comments != 182 {
		t.Fatalf("watch fallback: %+v %v", v, err)
	}
	if f.count("watch") == 0 {
		t.Error("watch page not used")
	}
	if short, err := c.isShortURL(ctx, "ShortTab001"); err != nil || !short {
		t.Errorf("isShortURL = %v %v", short, err)
	}
	if short, err := c.isShortURL(ctx, "BuqjgtOVrLw"); err != nil || short {
		t.Errorf("isShortURL long = %v %v", short, err)
	}
}

func TestKeylessSearchAndTrending(t *testing.T) {
	f := newFake(t)
	c := New(Config{Mode: "keyless"})
	ctx := context.Background()
	hits, err := c.SearchChannels(ctx, "μαγειρική", 3)
	if err != nil || len(hits) != 3 || hits[0].Source != "search" || hits[0].Query != "μαγειρική" {
		t.Fatalf("search: %+v %v", hits, err)
	}
	if empty, err := c.SearchChannels(ctx, "  ", 5); err != nil || empty == nil || len(empty) != 0 {
		t.Errorf("empty query: %#v %v", empty, err)
	}
	tr, err := c.TrendingChannels(ctx, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(tr) == 0 || len(tr) > 5 {
		t.Fatalf("trending: %d", len(tr))
	}
	for _, h := range tr {
		if h.Source != "trending" || !IsChannelID(h.ChannelID) || h.Hits == 0 || h.Country != "GR" {
			t.Errorf("trending hit %+v", h)
		}
	}
	if f.count("about") == 0 {
		t.Error("trending hits not enriched from the About panel")
	}
}

func TestKeylessCancel(t *testing.T) {
	newFake(t)
	c := New(Config{Mode: "keyless"})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.ListVideos(ctx, fakeChannel, ListOptions{Max: 5}); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled list: %v", err)
	}
	if _, err := c.GetChannel(ctx, fakeChannel); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled channel: %v", err)
	}
}
