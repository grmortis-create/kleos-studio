package youtube

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// ---------------------------------------------------------------------------
// fixture helpers
// ---------------------------------------------------------------------------

func readFixture(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture %s: %v", path, err)
	}
	return b
}

func loadJSON[T any](t *testing.T, path string) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(readFixture(t, path), &v); err != nil {
		t.Fatalf("decode fixture %s: %v", path, err)
	}
	return v
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func deepCopy(t *testing.T, v map[string]any) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(mustJSON(t, v), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

const (
	fakeChannel   = "UCjBCvQBVTh4XjPwtSMQNcFg"
	fakeGreekID   = "UCsRSJ506ktW0sx2-dY54RCQ"
	fakeBrokenID  = "UCbrowseFailsXXXXXXXXXXX"
	fakeAPIKey    = "test-key"
	fakeOAuthCode = "auth-code-123"
)

// fakeYouTube emulates youtube.com (InnerTube, RSS, /shorts/, /watch), the
// Data API v3, the OAuth token endpoint and the thumbnail upload endpoint.
type fakeYouTube struct {
	t   *testing.T
	srv *httptest.Server

	mu     sync.Mutex
	counts map[string]int

	// behaviour switches
	quotaExceeded bool
	noUULF        bool

	// recorded requests
	lastPut       []byte
	lastUpload    []byte
	lastUploadCT  string
	lastUploadURL string
	lastTokenForm url.Values

	videosPage  map[string]any
	contPage    map[string]any
	shortsPage  map[string]any
	aboutPage   map[string]any
	player      map[string]any
	playerShort map[string]any
	next        map[string]any
	searchChans map[string]any
	searchWeek  map[string]any
	gridToken   string
	dates       map[string]time.Time

	apiChannels map[string]any
	apiVideos   map[string]any
	apiErrors   map[string]any
}

func newFake(t *testing.T) *fakeYouTube {
	t.Helper()
	f := &fakeYouTube{t: t, counts: map[string]int{}}
	f.videosPage = loadJSON[map[string]any](t, "testdata/browse_channel_videos.json")
	f.contPage = loadJSON[map[string]any](t, "testdata/browse_continuation.json")
	f.shortsPage = loadJSON[map[string]any](t, "testdata/browse_channel_shorts.json")
	f.aboutPage = loadJSON[map[string]any](t, "testdata/browse_about.json")
	f.player = loadJSON[map[string]any](t, "testdata/player.json")
	f.playerShort = loadJSON[map[string]any](t, "testdata/player_short.json")
	f.next = loadJSON[map[string]any](t, "testdata/next.json")
	f.searchChans = loadJSON[map[string]any](t, "testdata/search_channels.json")
	f.searchWeek = loadJSON[map[string]any](t, "testdata/search_videos_week.json")
	f.apiChannels = loadJSON[map[string]any](t, "testdata/api/channels.json")
	f.apiVideos = loadJSON[map[string]any](t, "testdata/api/videos.json")
	f.apiErrors = loadJSON[map[string]any](t, "testdata/api/errors.json")

	// publish dates: grid videos newest first (one per day), shorts in between
	now := time.Date(2026, 10, 24, 12, 0, 0, 0, time.UTC)
	f.dates = map[string]time.Time{}
	p, err := parseChannelPage(f.videosPage, now)
	if err != nil {
		t.Fatal(err)
	}
	f.gridToken = p.Next
	more, _ := parseItems(continuationItems(f.contPage), now)
	for i, it := range append(append([]listItem{}, p.Items...), more...) {
		f.dates[it.ID] = now.Add(-time.Duration(i) * 48 * time.Hour)
	}
	sp, err := parseChannelPage(f.shortsPage, now)
	if err != nil {
		t.Fatal(err)
	}
	for i, it := range sp.Items {
		f.dates[it.ID] = now.Add(-time.Duration(i)*48*time.Hour - 24*time.Hour)
	}

	f.srv = httptest.NewServer(http.HandlerFunc(f.handle))
	t.Cleanup(f.srv.Close)

	oldWWW, oldAPI, oldAuth, oldToken, oldUpload := wwwBase, apiBase, oauthAuthEndpoint, oauthTokenEndpoint, uploadBase
	wwwBase = f.srv.URL
	apiBase = f.srv.URL + "/youtube/v3"
	oauthAuthEndpoint = f.srv.URL + "/o/oauth2/v2/auth"
	oauthTokenEndpoint = f.srv.URL + "/token"
	uploadBase = f.srv.URL + "/upload/youtube/v3"
	t.Cleanup(func() {
		wwwBase, apiBase, oauthAuthEndpoint, oauthTokenEndpoint, uploadBase = oldWWW, oldAPI, oldAuth, oldToken, oldUpload
	})
	return f
}

func (f *fakeYouTube) count(key string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.counts[key]
}

func (f *fakeYouTube) inc(key string) {
	f.mu.Lock()
	f.counts[key]++
	f.mu.Unlock()
}

func (f *fakeYouTube) writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (f *fakeYouTube) handle(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	switch {
	case strings.HasPrefix(path, "/youtubei/v1/"):
		f.innertube(w, r, strings.TrimPrefix(path, "/youtubei/v1/"))
	case strings.HasPrefix(path, "/shorts/"):
		f.inc("shorts-check")
		id := strings.TrimPrefix(path, "/shorts/")
		if id == "Kxztsw2NGb4" || id == "ShortTab001" {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.Header().Set("Location", "/watch?v="+id)
		w.WriteHeader(http.StatusSeeOther)
	case path == "/feeds/videos.xml":
		f.inc("rss")
		w.Header().Set("Content-Type", "application/atom+xml")
		_, _ = w.Write(readFixture(f.t, "testdata/feed.xml"))
	case path == "/watch":
		f.inc("watch")
		id := r.URL.Query().Get("v")
		pr := f.playerFor(id)
		if id == "aaaaaaaaaaa" {
			pr = map[string]any{"playabilityStatus": map[string]any{"status": "ERROR", "reason": "Video unavailable"}}
		}
		_, _ = fmt.Fprintf(w, "<html><script>var ytInitialPlayerResponse = %s;var meta = 1;</script><script>var ytInitialData = %s;</script></html>",
			mustJSON(f.t, pr), mustJSON(f.t, f.next))
	case strings.HasPrefix(path, "/youtube/v3/"):
		f.dataAPI(w, r, strings.TrimPrefix(path, "/youtube/v3/"))
	case path == "/token":
		f.token(w, r)
	case path == "/upload/youtube/v3/thumbnails/set":
		f.inc("thumbnails.set")
		b, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		f.lastUpload, f.lastUploadCT, f.lastUploadURL = b, r.Header.Get("Content-Type"), r.URL.String()
		f.mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer access-1" {
			f.writeJSON(w, 401, map[string]any{"error": map[string]any{"code": 401, "message": "Invalid Credentials", "errors": []any{map[string]any{"reason": "authError"}}}})
			return
		}
		f.writeJSON(w, 200, map[string]any{"kind": "youtube#thumbnailSetResponse", "items": []any{map[string]any{"default": map[string]any{"url": "https://i.ytimg.com/vi/x/default.jpg"}}}})
	default:
		http.NotFound(w, r)
	}
}

// playerFor builds a player response for any id from the recorded one.
func (f *fakeYouTube) playerFor(id string) map[string]any {
	if id == "Kxztsw2NGb4" {
		return f.playerShort
	}
	p := deepCopy(f.t, f.player)
	vd := asMap(p["videoDetails"])
	mf := asMap(dig(p, "microformat", "playerMicroformatRenderer"))
	vd["videoId"] = id
	mf["externalVideoId"] = id
	mf["canonicalUrl"] = "https://www.youtube.com/watch?v=" + id
	if strings.HasPrefix(id, "ShortTab") {
		mf["canonicalUrl"] = "https://www.youtube.com/shorts/" + id
		vd["lengthSeconds"] = "40"
	}
	if id == "ShortClip01" {
		delete(mf, "canonicalUrl") // forces the /shorts/ redirect check
	}
	if d, ok := f.dates[id]; ok {
		mf["publishDate"] = d.Format(time.RFC3339)
		mf["uploadDate"] = d.Format(time.RFC3339)
	}
	if id == "LiveStrm001" {
		vd["isLiveContent"] = true
	}
	return p
}

func (f *fakeYouTube) innertube(w http.ResponseWriter, r *http.Request, endpoint string) {
	f.inc("it:" + endpoint)
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	if gl, _ := dig(body, "context", "client", "gl").(string); gl == "" {
		f.t.Errorf("innertube %s without gl", endpoint)
	}
	if hl, _ := dig(body, "context", "client", "hl").(string); hl != "en" {
		f.t.Errorf("innertube %s hl=%q, want en", endpoint, hl)
	}
	if !strings.Contains(r.Header.Get("Cookie"), "SOCS=") {
		f.t.Errorf("innertube %s without consent cookie", endpoint)
	}
	str := func(k string) string { s, _ := body[k].(string); return s }
	switch endpoint {
	case "browse":
		if tok := str("continuation"); tok != "" {
			if tok == f.gridToken {
				f.writeJSON(w, 200, f.contPage)
				return
			}
			f.inc("about")
			f.writeJSON(w, 200, f.aboutPage)
			return
		}
		switch id := str("browseId"); {
		case id == fakeBrokenID:
			f.writeJSON(w, 400, map[string]any{"error": map[string]any{"code": 400, "message": "Request contains an invalid argument."}})
		case id == fakeChannel || id == fakeGreekID:
			switch str("params") {
			case defaultTabParams[tabShorts]:
				f.writeJSON(w, 200, f.shortsPage)
			default:
				f.writeJSON(w, 200, f.videosPage)
			}
		case containsStr(trendingTopicChannels, id):
			f.writeJSON(w, 200, f.searchWeek)
		default:
			f.writeJSON(w, 200, map[string]any{"alerts": []any{map[string]any{"alertRenderer": map[string]any{"type": "ERROR", "text": map[string]any{"simpleText": "This channel does not exist."}}}}})
		}
	case "player":
		id := str("videoId")
		switch id {
		case "aaaaaaaaaaa":
			f.writeJSON(w, 200, map[string]any{"playabilityStatus": map[string]any{"status": "ERROR", "reason": "Video unavailable"}})
		case "WatchOnly01":
			f.writeJSON(w, 200, map[string]any{"playabilityStatus": map[string]any{"status": "UNPLAYABLE", "reason": "The page needs to be reloaded."}})
		default:
			f.writeJSON(w, 200, f.playerFor(id))
		}
	case "next":
		f.writeJSON(w, 200, f.next)
	case "search":
		if str("continuation") != "" {
			f.writeJSON(w, 200, map[string]any{"onResponseReceivedCommands": []any{}})
			return
		}
		if str("params") == searchParamChannels {
			f.writeJSON(w, 200, f.searchChans)
		} else {
			f.writeJSON(w, 200, f.searchWeek)
		}
	case "navigation/resolve_url":
		u := strings.ToLower(str("url"))
		switch {
		case strings.HasSuffix(u, "/@unboxholics"), strings.HasSuffix(u, "/user/unboxholics"):
			f.writeJSON(w, 200, map[string]any{"endpoint": map[string]any{"browseEndpoint": map[string]any{"browseId": fakeChannel, "params": "EgC4AQCSAwDyBgQKAjIA"}}})
		case strings.HasSuffix(u, "/@μαγειρική-υ4β"):
			f.writeJSON(w, 200, map[string]any{"endpoint": map[string]any{"browseEndpoint": map[string]any{"browseId": fakeGreekID}}})
		default:
			f.writeJSON(w, 404, map[string]any{"error": map[string]any{"code": 404, "message": "Requested entity was not found.", "status": "NOT_FOUND"}})
		}
	default:
		http.NotFound(w, r)
	}
}

func (f *fakeYouTube) apiError(w http.ResponseWriter, key string, status int) {
	f.writeJSON(w, status, f.apiErrors[key])
}

func (f *fakeYouTube) dataAPI(w http.ResponseWriter, r *http.Request, resource string) {
	q := r.URL.Query()
	oauth := strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ")
	f.inc("api:" + resource + ":" + r.Method)
	if !oauth {
		if q.Get("key") != fakeAPIKey {
			f.apiError(w, "keyInvalid", 400)
			return
		}
		if f.quotaExceeded {
			f.apiError(w, "quotaExceeded", 403)
			return
		}
	} else if r.Header.Get("Authorization") != "Bearer access-1" {
		f.writeJSON(w, 401, map[string]any{"error": map[string]any{"code": 401, "message": "Request had invalid authentication credentials.", "errors": []any{map[string]any{"reason": "authError"}}, "status": "UNAUTHENTICATED"}})
		return
	}
	switch resource {
	case "channels":
		items := asSlice(f.apiChannels["items"])
		var out []any
		switch {
		case q.Get("mine") == "true":
			out = items[:1]
		case q.Get("forHandle") != "":
			if strings.EqualFold(q.Get("forHandle"), "@unboxholics") {
				out = []any{map[string]any{"kind": "youtube#channel", "id": fakeChannel}}
			}
		case q.Get("forUsername") != "":
			if strings.EqualFold(q.Get("forUsername"), "unboxholics") {
				out = []any{map[string]any{"kind": "youtube#channel", "id": fakeChannel}}
			}
		default:
			ids := strings.Split(q.Get("id"), ",")
			for _, it := range items {
				if containsStr(ids, asMap(it)["id"].(string)) {
					out = append(out, it)
				}
			}
		}
		f.writeJSON(w, 200, map[string]any{"kind": "youtube#channelListResponse", "items": orEmpty(out)})
	case "videos":
		if r.Method == http.MethodPut {
			b, _ := io.ReadAll(r.Body)
			f.mu.Lock()
			f.lastPut = b
			f.mu.Unlock()
			if q.Get("part") != "snippet" {
				f.t.Errorf("videos.update part=%q", q.Get("part"))
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(b)
			return
		}
		if q.Get("chart") == "mostPopular" {
			if q.Get("videoCategoryId") == "1" {
				f.apiError(w, "chartNotFound", 404)
				return
			}
			_, _ = w.Write(readFixture(f.t, "testdata/api/mostpopular.json"))
			return
		}
		ids := strings.Split(q.Get("id"), ",")
		var out []any
		for _, it := range asSlice(f.apiVideos["items"]) {
			if containsStr(ids, asMap(it)["id"].(string)) {
				out = append(out, it)
			}
		}
		f.writeJSON(w, 200, map[string]any{"kind": "youtube#videoListResponse", "items": orEmpty(out)})
	case "playlistItems":
		pl := q.Get("playlistId")
		switch {
		case strings.HasPrefix(pl, "UULF") && f.noUULF:
			f.apiError(w, "playlistNotFound", 404)
		case pl == "UULF"+fakeChannel[2:] && q.Get("pageToken") == "":
			_, _ = w.Write(readFixture(f.t, "testdata/api/playlist_uulf_1.json"))
		case pl == "UULF"+fakeChannel[2:]:
			_, _ = w.Write(readFixture(f.t, "testdata/api/playlist_uulf_2.json"))
		case pl == "UU"+fakeChannel[2:]:
			_, _ = w.Write(readFixture(f.t, "testdata/api/playlist_uu.json"))
		default:
			f.apiError(w, "playlistNotFound", 404)
		}
	case "search":
		if q.Get("type") != "channel" || q.Get("regionCode") != "GR" || q.Get("relevanceLanguage") != "el" {
			f.t.Errorf("search.list params: %v", q)
		}
		_, _ = w.Write(readFixture(f.t, "testdata/api/search_channels.json"))
	default:
		http.NotFound(w, r)
	}
}

func orEmpty(v []any) []any {
	if v == nil {
		return []any{}
	}
	return v
}

func (f *fakeYouTube) token(w http.ResponseWriter, r *http.Request) {
	f.inc("token")
	_ = r.ParseForm()
	f.mu.Lock()
	f.lastTokenForm = r.PostForm
	f.mu.Unlock()
	if r.PostForm.Get("client_secret") != "secret" {
		f.writeJSON(w, 401, map[string]any{"error": "invalid_client", "error_description": "The OAuth client was not found."})
		return
	}
	switch r.PostForm.Get("grant_type") {
	case "authorization_code":
		if r.PostForm.Get("code") != fakeOAuthCode {
			f.writeJSON(w, 400, f.apiErrors["invalidGrant"])
			return
		}
		f.writeJSON(w, 200, map[string]any{"access_token": "access-1", "expires_in": 3599, "refresh_token": "refresh-1", "scope": ScopeYouTubeForceSSL, "token_type": "Bearer"})
	case "refresh_token":
		if r.PostForm.Get("refresh_token") != "refresh-1" {
			f.writeJSON(w, 400, f.apiErrors["invalidGrant"])
			return
		}
		f.writeJSON(w, 200, map[string]any{"access_token": "access-1", "expires_in": 3599, "scope": ScopeYouTubeForceSSL, "token_type": "Bearer"})
	default:
		f.writeJSON(w, 400, map[string]any{"error": "unsupported_grant_type"})
	}
}
