package youtube

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// Offline tests of api mode with hand-written Data API v3 fixtures.

func apiClient(mode string) *Client {
	return New(Config{APIKey: fakeAPIKey, Mode: mode})
}

func TestAPIGetChannel(t *testing.T) {
	f := newFake(t)
	c := apiClient("api")
	if c.Mode() != "api" {
		t.Fatalf("mode %s", c.Mode())
	}
	cr, err := c.GetChannel(context.Background(), fakeChannel)
	if err != nil {
		t.Fatal(err)
	}
	if cr.Title != "Unboxholics" || cr.Country != "GR" || cr.Subscribers != 1_130_000 || cr.TotalViews != 529_741_743 || cr.VideoCount != 1678 {
		t.Errorf("stats: %+v", cr)
	}
	// customUrl is lower-case in the API; the About panel keeps the real case
	if cr.Handle != "@Unboxholics" {
		t.Errorf("handle %q", cr.Handle)
	}
	if !strings.Contains(cr.AvatarURL, "s800") || !strings.HasPrefix(cr.BannerURL, "https://yt3.googleusercontent.com/") {
		t.Errorf("images %q %q", cr.AvatarURL, cr.BannerURL)
	}
	if cr.JoinedAt == nil || cr.JoinedAt.Year() != 2012 {
		t.Errorf("joined %v", cr.JoinedAt)
	}
	wantKW := []string{"Unboxholics", "uh", "karpas", "sakis karpas", "σακης", "σακης καρπας", "tech videos uh"}
	if strings.Join(cr.Keywords, "|") != strings.Join(wantKW, "|") {
		t.Errorf("keywords %q", cr.Keywords)
	}
	if len(cr.Emails) != 1 || cr.Emails[0] != "business@unboxholics.com" {
		t.Errorf("emails %q", cr.Emails)
	}
	if len(cr.Links) < 5 || f.count("about") != 1 {
		t.Errorf("about links not scraped keyless: %d links, %d about calls", len(cr.Links), f.count("about"))
	}
	u := c.Usage()
	if u.UnitsToday != 1 || u.Requests != 1 || u.ByMethod["channels.list"] != 1 || u.QuotaLimit != 10000 || u.Day == "" {
		t.Errorf("usage %+v", u)
	}
	if _, err := c.GetChannel(context.Background(), "UCnonexistent0000000000A"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing channel: %v", err)
	}
}

func TestAPIListVideosLongForm(t *testing.T) {
	f := newFake(t)
	c := apiClient("api")
	var progress int
	vids, err := c.ListVideos(context.Background(), fakeChannel, ListOptions{Max: 30, Progress: func(d, tot int) { progress++ }})
	if err != nil {
		t.Fatal(err)
	}
	if len(vids) != 5 {
		t.Fatalf("got %d videos", len(vids))
	}
	if f.count("api:playlistItems:GET") != 2 || f.count("api:videos:GET") != 2 {
		t.Errorf("calls: playlistItems=%d videos=%d", f.count("api:playlistItems:GET"), f.count("api:videos:GET"))
	}
	if f.count("shorts-check") != 0 {
		t.Error("UULF playlist needs no shorts check")
	}
	u := c.Usage()
	if u.UnitsToday != 4 || u.ByMethod["playlistItems.list"] != 2 || u.ByMethod["videos.list"] != 2 {
		t.Errorf("usage %+v", u)
	}
	v := vids[0]
	if v.ID != "BuqjgtOVrLw" || v.DurationSec != 11107 || len(v.Tags) != 3 || !v.TagsKnown || v.Likes != 5651 || v.Comments != 182 ||
		v.ThumbnailURL != "https://i.ytimg.com/vi/BuqjgtOVrLw/maxresdefault.jpg" || v.CategoryID != "24" ||
		v.DefaultLanguage != "el" || v.AudioLanguage != "el" || v.IsShort || v.IsLive || v.PublishedAt.IsZero() {
		t.Errorf("first video %+v", v)
	}
	byID := map[string]int{}
	for i, v := range vids {
		byID[v.ID] = i
		if i > 0 && v.PublishedAt.After(vids[i-1].PublishedAt) {
			t.Errorf("not sorted at %d", i)
		}
	}
	if !vids[byID["cNXONn-vWNc"]].HasCaptions || !vids[byID["c5e4DK6XIEA"]].MadeForKids {
		t.Error("captions / madeForKids not mapped")
	}
	if got := vids[byID["N56OT1KddAc"]]; got.ThumbnailURL != "https://i.ytimg.com/vi/N56OT1KddAc/hqdefault.jpg" || got.Likes != 0 || got.Tags == nil {
		t.Errorf("fallbacks: %+v", got)
	}
	if progress == 0 {
		t.Error("no progress")
	}
}

func TestAPIListVideosFiltersAndFallback(t *testing.T) {
	f := newFake(t)
	f.noUULF = true // channel without the long-form playlist -> UU + filtering
	c := apiClient("api")
	vids, err := c.ListVideos(context.Background(), fakeChannel, ListOptions{Max: 30})
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, v := range vids {
		ids[v.ID] = true
	}
	for _, want := range []string{"BuqjgtOVrLw", "Premiere001", "ShortClip01"} {
		if !ids[want] {
			t.Errorf("%s missing from %v", want, ids)
		}
	}
	for _, unwanted := range []string{"LiveStrm001", "Upcoming001", "Kxztsw2NGb4"} {
		if ids[unwanted] {
			t.Errorf("%s should be filtered out", unwanted)
		}
	}
	if f.count("shorts-check") == 0 {
		t.Error("expected /shorts/ checks for videos <= 180 s")
	}

	all, err := c.ListVideos(context.Background(), fakeChannel, ListOptions{Max: 30, IncludeShorts: true, IncludeLive: true})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, v := range all {
		switch v.ID {
		case "Kxztsw2NGb4":
			got["short"] = v.IsShort
		case "ShortClip01":
			got["clip-not-short"] = !v.IsShort
		case "LiveStrm001":
			got["live"] = v.IsLive
		case "Premiere001":
			got["premiere-not-live"] = !v.IsLive
		case "Upcoming001":
			got["upcoming"] = v.IsLive
		}
	}
	for _, k := range []string{"short", "clip-not-short", "live", "premiere-not-live", "upcoming"} {
		if !got[k] {
			t.Errorf("classification %s failed (%v)", k, got)
		}
	}
}

func TestAPIListVideosShortsOnly(t *testing.T) {
	newFake(t) // no UUSH playlist in the fake -> UU + keep only Shorts
	c := apiClient("api")
	vids, err := c.ListVideos(context.Background(), fakeChannel, ListOptions{Max: 30, ShortsOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(vids) == 0 {
		t.Fatal("expected the Short from the uploads playlist")
	}
	for _, v := range vids {
		if !v.IsShort {
			t.Errorf("%s is not a Short", v.ID)
		}
	}
	if vids[0].ID != "Kxztsw2NGb4" {
		t.Errorf("got %s", vids[0].ID)
	}
}

func TestAPIGetVideoAndResolve(t *testing.T) {
	newFake(t)
	c := apiClient("api")
	ctx := context.Background()
	v, err := c.GetVideo(ctx, "https://youtu.be/Kxztsw2NGb4")
	if err != nil || !v.IsShort || v.DurationSec != 84 {
		t.Fatalf("short via api: %+v %v", v, err)
	}
	if _, err := c.GetVideo(ctx, "zzzzzzzzzzz"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing: %v", err)
	}
	for _, in := range []string{"@Unboxholics", "https://www.youtube.com/user/Unboxholics", "https://www.youtube.com/watch?v=BuqjgtOVrLw"} {
		if id, err := c.ResolveChannel(ctx, in); err != nil || id != fakeChannel {
			t.Errorf("resolve %q = %q %v", in, id, err)
		}
	}
	if c.Usage().ByMethod["channels.list"] != 2 {
		t.Errorf("forHandle/forUsername not used: %+v", c.Usage())
	}
}

func TestAPISearchAndTrending(t *testing.T) {
	newFake(t)
	c := apiClient("api")
	ctx := context.Background()
	hits, err := c.SearchChannels(ctx, "μαγειρική", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 2 || hits[0].Title != "Άκης Πετρετζίκης" || hits[0].Subscribers != 1_220_000 || hits[0].Handle != "@akis_petretzikis" || hits[0].Country != "GR" {
		t.Fatalf("hits %+v", hits)
	}
	if hits[1].Subscribers != 0 || hits[1].VideoCount != 2100 {
		t.Errorf("hidden subscribers: %+v", hits[1])
	}
	if u := c.Usage(); u.ByMethod["search.list"] != 100 || u.UnitsToday != 101 {
		t.Errorf("search quota %+v", u)
	}
	tr, err := c.TrendingChannels(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(tr) != 2 || tr[0].ChannelID != "UCRQB92ym7BcpJnx5G3nC8EA" || tr[0].Source != "trending" || tr[0].Hits <= tr[1].Hits {
		t.Errorf("trending %+v", tr)
	}
}

func TestAPIQuotaFallback(t *testing.T) {
	f := newFake(t)
	f.quotaExceeded = true

	// explicit api mode: clear error, no fallback
	c := apiClient("api")
	_, err := c.GetChannel(context.Background(), fakeChannel)
	if !errors.Is(err, ErrQuotaExceeded) || !strings.Contains(err.Error(), "quotaExceeded") || strings.Contains(err.Error(), "<a") {
		t.Fatalf("api mode error: %v", err)
	}
	if c.Usage().UnitsToday != 0 {
		t.Errorf("quota errors must not count units")
	}

	// auto mode: falls back to keyless and stays there until PT midnight
	a := apiClient("auto")
	if a.Mode() != "api" {
		t.Fatalf("auto with key should start in api mode")
	}
	cr, err := a.GetChannel(context.Background(), fakeChannel)
	if err != nil || cr.Title != "Unboxholics" {
		t.Fatalf("auto fallback: %+v %v", cr, err)
	}
	u := a.Usage()
	if a.Mode() != "keyless" || !u.Fallback || !strings.Contains(u.FallbackReason, "quota") || u.FallbackUntil == "" {
		t.Errorf("after fallback: mode=%s usage=%+v", a.Mode(), u)
	}
	before := f.count("api:channels:GET")
	if _, err := a.GetChannel(context.Background(), fakeChannel); err != nil {
		t.Fatal(err)
	}
	if f.count("api:channels:GET") != before {
		t.Error("API called again while suspended")
	}
}

func TestAPIKeyInvalid(t *testing.T) {
	newFake(t)
	c := New(Config{APIKey: "wrong", Mode: "api"})
	_, err := c.SearchChannels(context.Background(), "x", 5)
	if !errors.Is(err, ErrKeyInvalid) || !strings.Contains(err.Error(), "API key not valid") {
		t.Fatalf("err = %v", err)
	}
	a := New(Config{APIKey: "wrong"}) // auto
	hits, err := a.SearchChannels(context.Background(), "μαγειρική", 2)
	if err != nil || len(hits) != 2 || a.Mode() != "keyless" {
		t.Fatalf("auto fallback on bad key: %v %d %s", err, len(hits), a.Mode())
	}
}

func TestModeSelection(t *testing.T) {
	tests := []struct {
		cfg  Config
		want string
	}{
		{Config{}, "keyless"},
		{Config{APIKey: "k"}, "api"},
		{Config{APIKey: "k", Mode: "AUTO"}, "api"},
		{Config{APIKey: "k", Mode: "keyless"}, "keyless"},
		{Config{Mode: "api"}, "keyless"}, // no key: nothing else is possible
		{Config{APIKey: "k", Mode: "api"}, "api"},
	}
	for _, tt := range tests {
		if got := New(tt.cfg).Mode(); got != tt.want {
			t.Errorf("Mode(%+v) = %s, want %s", tt.cfg, got, tt.want)
		}
	}
	var zero Client // zero value must not panic
	if zero.Mode() != "keyless" || zero.Usage().Mode != "keyless" {
		t.Error("zero client")
	}
}
