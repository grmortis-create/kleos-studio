package youtube

import (
	"encoding/base64"
	"errors"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"kleos/internal/model"
)

func TestParseVideoID(t *testing.T) {
	tests := []struct{ in, want string }{
		{"BuqjgtOVrLw", "BuqjgtOVrLw"},
		{"  BuqjgtOVrLw  ", "BuqjgtOVrLw"},
		{"https://www.youtube.com/watch?v=BuqjgtOVrLw", "BuqjgtOVrLw"},
		{"https://www.youtube.com/watch?feature=share&v=BuqjgtOVrLw&t=42s", "BuqjgtOVrLw"},
		{"youtube.com/watch?v=BuqjgtOVrLw", "BuqjgtOVrLw"},
		{"m.youtube.com/watch?v=BuqjgtOVrLw", "BuqjgtOVrLw"},
		{"https://music.youtube.com/watch?v=BuqjgtOVrLw&list=RD", "BuqjgtOVrLw"},
		{"https://youtu.be/BuqjgtOVrLw", "BuqjgtOVrLw"},
		{"youtu.be/BuqjgtOVrLw?si=abc", "BuqjgtOVrLw"},
		{"https://www.youtube.com/shorts/Kxztsw2NGb4", "Kxztsw2NGb4"},
		{"https://youtube.com/shorts/Kxztsw2NGb4?si=x", "Kxztsw2NGb4"},
		{"https://www.youtube.com/embed/BuqjgtOVrLw?start=10", "BuqjgtOVrLw"},
		{"https://www.youtube-nocookie.com/embed/BuqjgtOVrLw", "BuqjgtOVrLw"},
		{"https://www.youtube.com/live/BuqjgtOVrLw?feature=share", "BuqjgtOVrLw"},
		{"https://www.youtube.com/v/BuqjgtOVrLw", "BuqjgtOVrLw"},
		{"/watch?v=BuqjgtOVrLw", "BuqjgtOVrLw"},
		// YouTube Studio (where unlisted videos are found)
		{"https://studio.youtube.com/video/BuqjgtOVrLw/edit", "BuqjgtOVrLw"},
		{"studio.youtube.com/video/BuqjgtOVrLw/analytics/tab-overview/period-default", "BuqjgtOVrLw"},
		// a link inside other text, quotes around it
		{"my new video: https://youtu.be/BuqjgtOVrLw?si=x check it", "BuqjgtOVrLw"},
		{"<https://www.youtube.com/watch?v=BuqjgtOVrLw>", "BuqjgtOVrLw"},
		{"\"https://youtu.be/BuqjgtOVrLw\"", "BuqjgtOVrLw"},
		{"https://www.youtube.com/video/BuqjgtOVrLw", ""},
		{"see https://www.youtube.com/@Unboxholics now", ""},
		{"https://www.youtube.com/@Unboxholics", ""},
		{"https://www.youtube.com/channel/UCjBCvQBVTh4XjPwtSMQNcFg", ""},
		{"https://example.com/watch?v=BuqjgtOVrLw", ""},
		{"not a video", ""},
		{"", ""},
		{"short", ""},
	}
	for _, tt := range tests {
		if got := ParseVideoID(tt.in); got != tt.want {
			t.Errorf("ParseVideoID(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestParseChannelRef(t *testing.T) {
	greek := "Μαγειρική-υ4β"
	enc := url.PathEscape(greek)
	tests := []struct {
		in    string
		kind  refKind
		value string
	}{
		{"https://www.youtube.com/@Unboxholics", refHandle, "Unboxholics"},
		{"https://www.youtube.com/@Unboxholics/videos", refHandle, "Unboxholics"},
		{"https://www.youtube.com/@Unboxholics/about?si=xyz", refHandle, "Unboxholics"},
		{"youtube.com/@Unboxholics", refHandle, "Unboxholics"},
		{"www.youtube.com/@Unboxholics/", refHandle, "Unboxholics"},
		{"m.youtube.com/@Unboxholics", refHandle, "Unboxholics"},
		{"@Unboxholics", refHandle, "Unboxholics"},
		{"@Unboxholics/videos", refHandle, "Unboxholics"},
		{"akis_petretzikis", refHandle, "akis_petretzikis"},
		{"Unboxholics", refAmbiguous, "Unboxholics"}, // 11 chars: handle or video id
		{"https://www.youtube.com/@" + enc, refHandle, greek},
		{"https://www.youtube.com/@" + greek + "/shorts", refHandle, greek},
		{"@" + greek, refHandle, greek},
		{"@" + enc, refHandle, greek},
		{"https://www.youtube.com/channel/UCjBCvQBVTh4XjPwtSMQNcFg", refID, "UCjBCvQBVTh4XjPwtSMQNcFg"},
		{"/channel/UCjBCvQBVTh4XjPwtSMQNcFg/videos", refID, "UCjBCvQBVTh4XjPwtSMQNcFg"},
		{"UCjBCvQBVTh4XjPwtSMQNcFg", refID, "UCjBCvQBVTh4XjPwtSMQNcFg"},
		{"https://www.youtube.com/c/Unboxholics", refCustom, "Unboxholics"},
		{"https://www.youtube.com/c/Unboxholics/featured", refCustom, "Unboxholics"},
		{"https://www.youtube.com/user/Unboxholics", refUser, "Unboxholics"},
		{"youtube.com/user/Unboxholics/videos", refUser, "Unboxholics"},
		{"https://www.youtube.com/Unboxholics", refCustom, "Unboxholics"},
		{"https://www.youtube.com/watch?v=BuqjgtOVrLw", refVideo, "BuqjgtOVrLw"},
		{"https://youtu.be/BuqjgtOVrLw?si=1", refVideo, "BuqjgtOVrLw"},
		{"https://www.youtube.com/shorts/Kxztsw2NGb4", refVideo, "Kxztsw2NGb4"},
		{"https://www.youtube.com/results?search_query=x", refInvalid, ""},
		{"https://example.com/@Unboxholics", refInvalid, ""},
		{"two words", refInvalid, ""},
		{"", refInvalid, ""},
	}
	for _, tt := range tests {
		got := parseChannelRef(tt.in)
		if got.kind != tt.kind || got.value != tt.value {
			t.Errorf("parseChannelRef(%q) = {%d %q}, want {%d %q}", tt.in, got.kind, got.value, tt.kind, tt.value)
		}
	}
}

func TestParseCount(t *testing.T) {
	tests := []struct {
		in   string
		want int64
	}{
		{"1.2K", 1200},
		{"12.5M", 12_500_000},
		{"1,234", 1234},
		{"1.13M subscribers", 1_130_000},
		{"7.22M subscribers", 7_220_000},
		{"529,741,743 views", 529_741_743},
		{"1,678 videos", 1678},
		{"1.6K videos", 1600},
		{"206K views", 206_000},
		{"1 view", 1},
		{"No views", 0},
		{"3 subscribers", 3},
		{"2.1B views", 2_100_000_000},
		{"1.13 million subscribers", 1_130_000},
		{"82.611 προβολές", 82611},
		{"1,2 χιλ. προβολές", 1200},
		{"3,4 εκ. συνδρομητές", 3_400_000},
		{"182", 182},
		{"like this video along with 5,651 other people", 5651},
		{"", 0},
		{"abc", 0},
		{"5 minutes", 5},
	}
	for _, tt := range tests {
		if got := ParseCount(tt.in); got != tt.want {
			t.Errorf("ParseCount(%q) = %d, want %d", tt.in, got, tt.want)
		}
	}
}

func TestParseISODuration(t *testing.T) {
	tests := []struct {
		in   string
		want int
	}{
		{"PT3H5M7S", 11107},
		{"PT9M36S", 576},
		{"PT45S", 45},
		{"PT1M", 60},
		{"PT1H", 3600},
		{"P1DT2H3M4S", 93784},
		{"P0D", 0},
		{"PT0S", 0},
		{"P1W", 604800},
		{"PT1.5S", 2},
		{"", 0},
		{"garbage", 0},
		{"PT5X", 0},
	}
	for _, tt := range tests {
		if got := ParseISODuration(tt.in); got != tt.want {
			t.Errorf("ParseISODuration(%q) = %d, want %d", tt.in, got, tt.want)
		}
	}
}

func TestParseClock(t *testing.T) {
	tests := []struct {
		in   string
		want int
	}{{"3:05:07", 11107}, {"9:36", 576}, {"0:59", 59}, {"SHORTS", -1}, {"LIVE", -1}, {"", -1}, {"1:", -1}}
	for _, tt := range tests {
		if got := parseClock(tt.in); got != tt.want {
			t.Errorf("parseClock(%q) = %d, want %d", tt.in, got, tt.want)
		}
	}
}

func TestParseRelative(t *testing.T) {
	now := time.Date(2026, 10, 27, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		in   string
		want time.Duration
		ok   bool
	}{
		{"3 days ago", 72 * time.Hour, true},
		{"Streamed 2 weeks ago", 14 * 24 * time.Hour, true},
		{"1 month ago", 30 * 24 * time.Hour, true},
		{"5 hours ago", 5 * time.Hour, true},
		{"1 year ago", 365 * 24 * time.Hour, true},
		{"Scheduled for 10/30/26", 0, false},
		{"πριν από 3 ημέρες", 72 * time.Hour, true},
		{"Μεταδόθηκε πριν από 2 εβδομάδες", 14 * 24 * time.Hour, true},
		{"πριν από 1 μήνα", 30 * 24 * time.Hour, true},
	}
	for _, tt := range tests {
		got, ok := parseRelative(tt.in, now)
		if ok != tt.ok || (ok && now.Sub(got) != tt.want) {
			t.Errorf("parseRelative(%q) = %v %v", tt.in, got, ok)
		}
	}
}

func TestParseTimes(t *testing.T) {
	if tm, ok := parseYTTime("2026-10-24T04:00:08-07:00"); !ok || !tm.Equal(time.Date(2026, 10, 24, 11, 0, 8, 0, time.UTC)) {
		t.Errorf("RFC3339 with offset: %v %v", tm, ok)
	}
	if tm, ok := parseYTTime("2026-10-24"); !ok || tm.Day() != 24 {
		t.Errorf("date only: %v %v", tm, ok)
	}
	if tm, ok := parseYTTime("20261024"); !ok || tm.Month() != time.October {
		t.Errorf("yt-dlp date: %v %v", tm, ok)
	}
	if tm, ok := parseJoined("Joined Jul 22, 2012"); !ok || tm.Year() != 2012 || tm.Month() != time.July || tm.Day() != 22 {
		t.Errorf("joined: %v %v", tm, ok)
	}
	if _, ok := parseYTTime("yesterday"); ok {
		t.Error("garbage parsed")
	}
}

func TestSplitKeywords(t *testing.T) {
	in := `Unboxholics uh karpas "sakis karpas" σακης "σακης καρπας" "tech videos uh" Unboxholics, gaming,tech “greek gaming”`
	want := []string{"Unboxholics", "uh", "karpas", "sakis karpas", "σακης", "σακης καρπας", "tech videos uh", "gaming", "tech", "greek gaming"}
	if got := SplitKeywords(in); !reflect.DeepEqual(got, want) {
		t.Errorf("SplitKeywords = %q\nwant %q", got, want)
	}
	if got := SplitKeywords(""); got == nil || len(got) != 0 {
		t.Errorf("empty keywords = %#v", got)
	}
}

func TestExtractEmails(t *testing.T) {
	tests := []struct {
		in   string
		want []string
	}{
		{"Business: Info@Unboxholics.com\nalso info@unboxholics.com", []string{"info@unboxholics.com"}},
		{"Για συνεργασίες: business [at] unboxholics [dot] com", []string{"business@unboxholics.com"}},
		{"contact (at) mail.gr", []string{"contact@mail.gr"}},
		{"logo@2x.png and me@site.gr.", []string{"me@site.gr"}},
		{"no mail here @handle", []string{}},
	}
	for _, tt := range tests {
		if got := ExtractEmails(tt.in); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("ExtractEmails(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestClassifyLink(t *testing.T) {
	tests := []struct{ in, plat, handle string }{
		{"https://instagram.com/unboxholics", model.PlatInstagram, "unboxholics"},
		{"https://www.instagram.com/unboxholics/", model.PlatInstagram, "unboxholics"},
		{"https://www.tiktok.com/@unboxholics", model.PlatTikTok, "unboxholics"},
		{"https://www.facebook.com/Unboxholics", model.PlatFacebook, "Unboxholics"},
		{"https://m.facebook.com/profile.php?id=123", model.PlatFacebook, "123"},
		{"http://twitter.com/unboxholics", model.PlatX, "unboxholics"},
		{"https://x.com/someone", model.PlatX, "someone"},
		{"https://www.threads.net/@someone", model.PlatThreads, "someone"},
		{"https://www.youtube.com/@Other", model.PlatYouTube, "Other"},
		{"https://discord.gg/abc", model.PlatDiscord, ""},
		{"https://www.twitch.tv/unboxholics", model.PlatTwitch, "unboxholics"},
		{"https://kick.com/streamer", model.PlatKick, "streamer"},
		{"https://www.patreon.com/creator", model.PlatPatreon, "creator"},
		{"https://open.spotify.com/show/xyz", model.PlatSpotify, ""},
		{"https://www.linkedin.com/in/me", model.PlatLinkedIn, ""},
		{"https://www.snapchat.com/add/me", model.PlatSnapchat, "me"},
		{"https://www.pinterest.com/akispetretzikis/", model.PlatPinterest, "akispetretzikis"},
		{"https://t.me/channel", model.PlatTelegram, "channel"},
		{"https://wa.me/3069", model.PlatWhatsApp, ""},
		{"https://linktr.ee/someone", model.PlatLinktree, "someone"},
		{"mailto:info@x.gr", model.PlatEmail, "info@x.gr"},
		{"https://www.otakustore.gr/unboxholics/", model.PlatWebsite, ""},
		{"https://shop.example.com", model.PlatShop, ""},
		{"https://teespring.com/stores/x", model.PlatShop, ""},
		{"unboxholics.com", model.PlatWebsite, ""},
		{"", model.PlatOther, ""},
	}
	for _, tt := range tests {
		p, h := ClassifyLink(tt.in)
		if p != tt.plat || h != tt.handle {
			t.Errorf("ClassifyLink(%q) = %q %q, want %q %q", tt.in, p, h, tt.plat, tt.handle)
		}
	}
}

func TestSmallHelpers(t *testing.T) {
	if got := CountryCode("Greece"); got != "GR" {
		t.Errorf("CountryCode(Greece) = %q", got)
	}
	if got := CountryCode("Cyprus"); got != "CY" {
		t.Errorf("CountryCode(Cyprus) = %q", got)
	}
	if got := CountryCode("gr"); got != "GR" {
		t.Errorf("CountryCode(gr) = %q", got)
	}
	if got := CountryCode("Atlantis"); got != "" {
		t.Errorf("CountryCode(Atlantis) = %q", got)
	}
	if CategoryID("Gaming") != "20" || CategoryID("Entertainment") != "24" || CategoryID("People & Blogs") != "22" || CategoryID("x") != "" {
		t.Error("CategoryID mapping")
	}
	if got := handleFromURL("http://www.youtube.com/@%CE%9C%CE%B1%CE%B3%CE%B5%CE%B9%CF%81%CE%B9%CE%BA%CE%AE-%CF%854%CE%B2"); got != "@Μαγειρική-υ4β" {
		t.Errorf("handleFromURL greek = %q", got)
	}
	if got := handleFromURL("/@Unboxholics/videos"); got != "@Unboxholics" {
		t.Errorf("handleFromURL = %q", got)
	}
	if got := unwrapRedirect("https://www.youtube.com/redirect?event=channel_description&redir_token=x&q=https%3A%2F%2Finstagram.com%2Funboxholics"); got != "https://instagram.com/unboxholics" {
		t.Errorf("unwrapRedirect = %q", got)
	}
	if got := cleanThumb("https://i.ytimg.com/vi/Kxztsw2NGb4/maxresdefault.jpg?sqp=-oaymwEmCIAKENAF&rs=AOn4CL"); got != "https://i.ytimg.com/vi/Kxztsw2NGb4/maxresdefault.jpg" {
		t.Errorf("cleanThumb = %q", got)
	}
	if got := absURL("//yt3.ggpht.com/a=s88"); got != "https://yt3.ggpht.com/a=s88" {
		t.Errorf("absURL = %q", got)
	}
	if got := normalizeHandle("unboxholics"); got != "@unboxholics" {
		t.Errorf("normalizeHandle = %q", got)
	}
	if got := tabName("/@Unboxholics/videos"); got != "videos" {
		t.Errorf("tabName = %q", got)
	}
	if got := tabName("/@Unboxholics"); got != "featured" {
		t.Errorf("tabName home = %q", got)
	}
	s := truncate("αβγδε", 5) // 2 bytes per letter: must not split a rune
	if !utf8.ValidString(s) || !strings.HasPrefix(s, "αβ") {
		t.Errorf("truncate split a rune: %q", s)
	}
	if !hasGreek("Καλημέρα") || hasGreek("hello") {
		t.Error("hasGreek")
	}
}

func TestAboutToken(t *testing.T) {
	tok := aboutToken("UCjBCvQBVTh4XjPwtSMQNcFg")
	raw, err := base64.URLEncoding.DecodeString(tok)
	if err != nil {
		t.Fatalf("token is not base64url: %v", err)
	}
	// field 80226972, wire type 2 => varint e2 a9 85 b2 02
	if !strings.HasPrefix(string(raw), "\xe2\xa9\x85\xb2\x02") {
		t.Errorf("unexpected token prefix % x", raw[:6])
	}
	if !strings.Contains(string(raw), "UCjBCvQBVTh4XjPwtSMQNcFg") {
		t.Error("channel id missing from token")
	}
	// the params (field 3) are URL-escaped base64 of {110:{3:{19:{1:uuid}}}}
	i := strings.Index(string(raw), "8gY")
	if i < 0 {
		t.Fatalf("params missing: %q", raw)
	}
	p, _ := url.QueryUnescape(string(raw[i:]))
	inner, err := base64.StdEncoding.DecodeString(p)
	if err != nil || !strings.HasPrefix(string(inner), "\xf2\x06") || len(inner) < 40 {
		t.Errorf("bad inner params %q (%v)", inner, err)
	}
	if aboutToken("UCjBCvQBVTh4XjPwtSMQNcFg") == tok {
		t.Error("tokens must use a fresh uuid")
	}
}

func TestAPIErrorMapping(t *testing.T) {
	errs := loadJSON[map[string]any](t, "testdata/api/errors.json")
	tests := []struct {
		key    string
		status int
		want   error
		reason string
	}{
		{"quotaExceeded", 403, ErrQuotaExceeded, "quotaExceeded"},
		{"keyInvalid", 400, ErrKeyInvalid, "API_KEY_INVALID"},
		{"accessNotConfigured", 403, ErrAccessNotConfigured, "accessNotConfigured"},
		{"chartNotFound", 404, ErrNotFound, "videoChartNotFound"},
		{"playlistNotFound", 404, ErrNotFound, "playlistNotFound"},
		{"forbidden", 403, ErrForbidden, "forbidden"},
		{"invalidGrant", 400, ErrUnauthorized, "invalid_grant"},
	}
	for _, tt := range tests {
		body := mustJSON(t, errs[tt.key])
		e := parseAPIError("x.list", tt.status, body)
		if e.Reason != tt.reason {
			t.Errorf("%s: reason %q, want %q", tt.key, e.Reason, tt.reason)
		}
		if !errors.Is(e, tt.want) {
			t.Errorf("%s: %v is not %v", tt.key, e, tt.want)
		}
		if strings.Contains(e.Error(), "<a href") {
			t.Errorf("%s: html not stripped: %s", tt.key, e.Error())
		}
	}
	if e := parseAPIError("x", 502, []byte("<html>bad gateway</html>")); e.Status != 502 || e.Message == "" {
		t.Errorf("non-json error: %+v", e)
	}
}

func TestTTLCache(t *testing.T) {
	c := newTTLCache(3)
	c.set("a", 1, time.Minute)
	c.set("b", 2, time.Millisecond)
	if v, ok := c.get("a"); !ok || v.(int) != 1 {
		t.Error("get a")
	}
	time.Sleep(5 * time.Millisecond)
	if _, ok := c.get("b"); ok {
		t.Error("b should be expired")
	}
	for i := 0; i < 10; i++ {
		c.set(string(rune('c'+i)), i, time.Minute)
	}
	if len(c.data) > 3 {
		t.Errorf("cache grew to %d", len(c.data))
	}
	calls := 0
	fn := func() (int, error) { calls++; return 42, nil }
	for i := 0; i < 3; i++ {
		if v, err := cached(c, "answer", time.Minute, fn); err != nil || v != 42 {
			t.Fatal("cached")
		}
	}
	if calls != 1 {
		t.Errorf("fn called %d times", calls)
	}
	_, err := cached(c, "e", time.Minute, func() (int, error) { return 0, errors.New("boom") })
	if err == nil {
		t.Error("error swallowed")
	}
	if _, ok := c.get("e"); ok {
		t.Error("errors must not be cached")
	}
}

func TestPacificDay(t *testing.T) {
	// 2026-10-27 06:30 UTC is still 2026-10-26 in California (PDT, UTC-7)
	p := pacificNow(time.Date(2026, 10, 27, 6, 30, 0, 0, time.UTC))
	if p.Format("2006-01-02") != "2026-10-26" {
		t.Errorf("pacific day = %s", p.Format(time.RFC3339))
	}
	next := nextPacificMidnight(time.Date(2026, 10, 27, 6, 30, 0, 0, time.UTC))
	if next.UTC().Format("2006-01-02T15") != "2026-10-27T07" {
		t.Errorf("next PT midnight = %s", next.UTC())
	}
}
