package social

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeHosts points every platform host at one httptest server.
func fakeHosts(t *testing.T, mux *http.ServeMux) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(mux)
	old := Hosts
	Hosts.InstagramWWW, Hosts.InstagramAPI, Hosts.InstagramGraph = srv.URL, srv.URL, srv.URL
	Hosts.FacebookWWW, Hosts.FacebookGraph, Hosts.TikTokWWW, Hosts.TikTokAPI = srv.URL, srv.URL, srv.URL, srv.URL
	t.Cleanup(func() { Hosts = old; srv.Close() })
	return srv
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func metaErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, 400, map[string]any{"error": map[string]any{"message": msg, "type": "OAuthException", "code": code, "fbtrace_id": "x"}})
}

func pngBytes(w, h int) []byte {
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewRGBA(image.Rect(0, 0, w, h)))
	return b.Bytes()
}

func TestStateSignParse(t *testing.T) {
	key := []byte("k1")
	st := State{Return: "http://127.0.0.1:7654/api/social/oauth/instagram/callback", Nonce: "n1", Platform: Instagram, CreatorID: 7, Expires: time.Now().Add(time.Minute).Unix()}
	s := SignState(key, st)
	got, err := ParseState(key, s, time.Now())
	if err != nil || got != st {
		t.Fatalf("round trip: %+v %v", got, err)
	}
	if _, err := ParseState([]byte("other"), s, time.Now()); !errors.Is(err, ErrBadState) {
		t.Error("foreign key accepted")
	}
	payload, sig, _ := strings.Cut(s, ".")
	if _, err := ParseState(key, payload+"x."+sig, time.Now()); !errors.Is(err, ErrBadState) {
		t.Error("tampered payload accepted")
	}
	if _, err := ParseState(key, s, time.Now().Add(2*time.Minute)); !errors.Is(err, ErrBadState) {
		t.Error("expired state accepted")
	}
	for raw, want := range map[string]bool{
		"http://127.0.0.1:7654/cb": true, "http://localhost:9/cb": true, "http://[::1]:7654/x": false, "http://LOCALHOST:1/x": true,
		"https://evil.example/cb": false, "http://127.0.0.1.evil.example/cb": false, "javascript:alert(1)": false, "": false,
	} {
		if LoopbackReturn(raw) != want {
			t.Errorf("LoopbackReturn(%q) = %v", raw, !want)
		}
	}
}

func TestFlowsSingleUse(t *testing.T) {
	f := NewFlows()
	f.Put("a", Flow{Platform: TikTok, Verifier: "v"})
	if fl, ok := f.Take("a"); !ok || fl.Verifier != "v" {
		t.Fatal("flow not returned")
	}
	if _, ok := f.Take("a"); ok {
		t.Fatal("flow used twice")
	}
	f.Put("b", Flow{Expires: time.Now().Add(-time.Second)})
	if _, ok := f.Take("b"); ok {
		t.Fatal("expired flow returned")
	}
}

func TestTikTokPKCEHex(t *testing.T) {
	// SHA-256("abc"), hex: TikTok's desktop flow wants hex, not base64url.
	if got := ChallengeHex("abc"); got != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Fatalf("challenge %s", got)
	}
	v := NewVerifier()
	if len(v) < 43 || len(v) > 128 {
		t.Fatalf("verifier length %d", len(v))
	}
	for _, r := range v {
		if !strings.ContainsRune(verifierChars, r) {
			t.Fatalf("verifier char %q", r)
		}
	}
	if NewVerifier() == v {
		t.Fatal("verifier not random")
	}
	app := TTApp{ClientKey: "ck", ClientSecret: "cs", RedirectURI: "http://127.0.0.1:7654/api/social/oauth/tiktok/callback"}
	u, _ := url.Parse(app.AuthURL("st", v))
	q := u.Query()
	for k, want := range map[string]string{"client_key": "ck", "scope": TTScopes, "response_type": "code", "redirect_uri": app.RedirectURI,
		"state": "st", "code_challenge": ChallengeHex(v), "code_challenge_method": "S256"} {
		if q.Get(k) != want {
			t.Errorf("%s = %q, want %q", k, q.Get(k), want)
		}
	}
	if u.Path != "/v2/auth/authorize/" {
		t.Errorf("path %s", u.Path)
	}
}

func TestInstagramExchangeAndRefresh(t *testing.T) {
	mux := http.NewServeMux()
	var shortForm url.Values
	var longQuery, refreshQuery url.Values
	mux.HandleFunc("POST /oauth/access_token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		shortForm = r.PostForm
		if r.PostForm.Get("code") == "bad" {
			writeJSON(w, 400, map[string]any{"error_type": "OAuthException", "code": 400, "error_message": "Matching code was not found or was already used"})
			return
		}
		// documented wrapped shape, numeric user id
		_, _ = io.WriteString(w, `{"data":[{"access_token":"short-1","user_id":17841400000000001,"permissions":"instagram_business_basic,instagram_business_manage_insights"}]}`)
	})
	mux.HandleFunc("GET /access_token", func(w http.ResponseWriter, r *http.Request) {
		longQuery = r.URL.Query()
		writeJSON(w, 200, map[string]any{"access_token": "long-1", "token_type": "bearer", "expires_in": 5184000})
	})
	mux.HandleFunc("GET /refresh_access_token", func(w http.ResponseWriter, r *http.Request) {
		refreshQuery = r.URL.Query()
		writeJSON(w, 200, map[string]any{"access_token": "long-2", "token_type": "bearer", "expires_in": 5184000})
	})
	fakeHosts(t, mux)
	app := IGApp{AppID: "app1", AppSecret: "sec1", RedirectURI: "https://relay.example/ig/"}
	u, _ := url.Parse(app.AuthURL("st"))
	if u.Path != "/oauth/authorize" || u.Query().Get("scope") != IGScopes || u.Query().Get("client_id") != "app1" || u.Query().Get("redirect_uri") != app.RedirectURI {
		t.Errorf("auth url %s", u)
	}
	tok, err := app.Exchange(context.Background(), "code-1#_")
	if err != nil {
		t.Fatal(err)
	}
	if shortForm.Get("code") != "code-1" || shortForm.Get("client_secret") != "sec1" || shortForm.Get("grant_type") != "authorization_code" || shortForm.Get("redirect_uri") != app.RedirectURI {
		t.Errorf("short form %v", shortForm)
	}
	if longQuery.Get("grant_type") != "ig_exchange_token" || longQuery.Get("access_token") != "short-1" || longQuery.Get("client_secret") != "sec1" {
		t.Errorf("long query %v", longQuery)
	}
	if tok.AccessToken != "long-1" || tok.UserID != "17841400000000001" || len(tok.Permissions) != 2 || time.Until(tok.ExpiresAt) < 59*24*time.Hour {
		t.Errorf("token %+v", tok)
	}
	// younger than 24 hours: not refreshed
	same, err := RefreshIG(context.Background(), tok)
	if err != nil || same.AccessToken != "long-1" || refreshQuery != nil {
		t.Fatalf("young token refreshed: %v %v", same, err)
	}
	tok.IssuedAt = time.Now().Add(-48 * time.Hour)
	nt, err := RefreshIG(context.Background(), tok)
	if err != nil || nt.AccessToken != "long-2" || refreshQuery.Get("grant_type") != "ig_refresh_token" || nt.UserID != tok.UserID {
		t.Fatalf("refresh: %+v %v %v", nt, err, refreshQuery)
	}
	tok.ExpiresAt = time.Now().Add(-time.Minute)
	if _, err := RefreshIG(context.Background(), tok); !errors.Is(err, ErrUnauthorized) {
		t.Errorf("expired token: %v", err)
	}
	if _, err := app.Exchange(context.Background(), "bad"); err == nil || !strings.Contains(err.Error(), "Matching code") {
		t.Errorf("bad code: %v", err)
	}
	if _, err := (IGApp{}).Exchange(context.Background(), "x"); !errors.Is(err, ErrNotConfigured) {
		t.Errorf("unconfigured: %v", err)
	}
	// flat answer shape
	tk, err := parseShortToken(json.RawMessage(`{"access_token":"a","user_id":"5","permissions":["x","y"]}`))
	if err != nil || tk.UserID != "5" || len(tk.Permissions) != 2 {
		t.Errorf("flat token %+v %v", tk, err)
	}
}

func TestInstagramFetch(t *testing.T) {
	mux := http.NewServeMux()
	var insightCalls atomic.Int32
	var mediaFields []string
	var mu sync.Mutex
	mux.HandleFunc("GET /v26.0/me", func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Query().Get("fields"), "biography") {
			metaErr(w, 100, "(#100) Tried accessing nonexisting field (biography)")
			return
		}
		_, _ = io.WriteString(w, `{"data":[{"id":"app-scoped","user_id":"1784","username":"Maria.Cooks","name":"Maria | Συνταγές","account_type":"MEDIA_CREATOR","profile_picture_url":"https://cdn/p.jpg","followers_count":12000,"follows_count":300,"media_count":3}]}`)
	})
	mux.HandleFunc("GET /v26.0/me/media", func(w http.ResponseWriter, r *http.Request) {
		f := r.URL.Query().Get("fields")
		mu.Lock()
		mediaFields = append(mediaFields, f)
		mu.Unlock()
		if strings.Contains(f, "media_product_type") {
			metaErr(w, 100, "(#100) media_product_type is only available with Facebook Login")
			return
		}
		srv := "http://" + r.Host
		if r.URL.Query().Get("after") == "" && !strings.Contains(r.URL.RawQuery, "page=2") {
			writeJSON(w, 200, map[string]any{"data": []map[string]any{
				{"id": "m1", "caption": "Γεμιστά συνταγή #συνταγες", "media_type": "VIDEO", "permalink": "https://ig/p/m1", "thumbnail_url": srv + "/cover.png", "timestamp": "2026-10-20T10:00:00+0000", "like_count": 100, "comments_count": 5},
				{"id": "m2", "caption": "Photo", "media_type": "IMAGE", "permalink": "https://ig/p/m2", "media_url": srv + "/cover.png", "timestamp": "2026-10-18T10:00:00+0000", "like_count": 50, "comments_count": 1},
			}, "paging": map[string]any{"cursors": map[string]any{"after": "c2"}, "next": srv + "/v26.0/me/media?page=2&fields=" + url.QueryEscape(f)}})
			return
		}
		writeJSON(w, 200, map[string]any{"data": []map[string]any{
			{"id": "m3", "caption": "Old", "media_type": "CAROUSEL_ALBUM", "permalink": "https://ig/p/m3", "timestamp": "2026-10-01T10:00:00+0000", "like_count": 10, "comments_count": 0},
		}, "paging": map[string]any{"cursors": map[string]any{"after": "c3"}}})
	})
	mux.HandleFunc("GET /v26.0/{id}/insights", func(w http.ResponseWriter, r *http.Request) {
		insightCalls.Add(1)
		id := r.PathValue("id")
		metric := r.URL.Query().Get("metric")
		if id == "1784" {
			if r.URL.Query().Get("metric_type") != "total_value" || r.URL.Query().Get("period") != "day" || r.URL.Query().Get("since") == "" {
				metaErr(w, 100, "bad account insights params")
				return
			}
			writeJSON(w, 200, map[string]any{"data": []map[string]any{
				{"name": "reach", "period": "day", "total_value": map[string]any{"value": 5000}},
				{"name": "views", "period": "day", "total_value": map[string]any{"value": 9000}},
				{"name": "accounts_engaged", "period": "day", "total_value": map[string]any{"value": 700}},
			}})
			return
		}
		ms := strings.Split(metric, ",")
		if len(ms) > 1 && id == "m1" {
			metaErr(w, 100, "(#100) Incompatible metric")
			return
		}
		var data []map[string]any
		for _, m := range ms {
			if m == "ig_reels_video_view_total_time" {
				metaErr(w, 100, "(#100) metric not supported")
				return
			}
			v := map[string]int{"views": 2000, "reach": 1500, "likes": 100, "comments": 5, "shares": 30, "saved": 12, "total_interactions": 147, "ig_reels_avg_watch_time": 7400}[m]
			data = append(data, map[string]any{"name": m, "period": "lifetime", "values": []map[string]any{{"value": v}}})
		}
		writeJSON(w, 200, map[string]any{"data": data})
	})
	cover := pngBytes(90, 160)
	mux.HandleFunc("GET /cover.png", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(cover) })
	fakeHosts(t, mux)

	tok := &IGToken{AccessToken: "long-1", UserID: "1784", IssuedAt: time.Now(), ExpiresAt: time.Now().Add(50 * 24 * time.Hour)}
	var progress atomic.Int32
	f, err := FetchInstagram(context.Background(), tok, 50, func(done, total int) { progress.Add(1) })
	if err != nil {
		t.Fatal(err)
	}
	a := f.Account
	if a.Handle != "maria.cooks" || a.DisplayName != "Maria | Συνταγές" || a.AccountType != TypeCreator || a.Followers != 12000 || a.PlatformID != "1784" || !a.Connected {
		t.Errorf("account %+v", a)
	}
	if a.Insights == nil || a.Insights.Reach != 5000 || a.Insights.AccountsEngaged != 700 {
		t.Errorf("account insights %+v", a.Insights)
	}
	if len(f.Posts) != 3 || f.NoCaptions {
		t.Fatalf("posts %d noCaptions %v (fields tried: %v)", len(f.Posts), f.NoCaptions, mediaFields)
	}
	m1 := f.Posts[0]
	if m1.Kind != KindReel || !m1.HasInsights || m1.Reach != 1500 || m1.Shares != 30 || m1.Saves != 12 || m1.AvgWatchSec != 7.4 || m1.TotalWatchSec != 0 {
		t.Errorf("m1 %+v", m1)
	}
	if m1.Width != 90 || m1.Height != 160 || !m1.SizeFromCover {
		t.Errorf("cover size %dx%d", m1.Width, m1.Height)
	}
	if f.Posts[1].Kind != KindImage || f.Posts[2].Kind != KindCarousel {
		t.Errorf("kinds %s %s", f.Posts[1].Kind, f.Posts[2].Kind)
	}
	if !strings.Contains(strings.Join(f.Warnings, " "), "reel.ig_reels_video_view_total_time") {
		t.Errorf("refused metric not reported: %v", f.Warnings)
	}
	if progress.Load() != 3 {
		t.Errorf("progress calls %d", progress.Load())
	}
}

func TestInstagramMediaWithoutCaptions(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v26.0/me/media", func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Query().Get("fields"), "caption") {
			metaErr(w, 100, "(#100) caption requires Facebook Login")
			return
		}
		writeJSON(w, 200, map[string]any{"data": []map[string]any{{"id": "m1", "media_type": "VIDEO", "timestamp": "2026-10-20T10:00:00+0000", "like_count": 1, "comments_count": 0}}})
	})
	fakeHosts(t, mux)
	posts, noCaptions, err := IGMedia(context.Background(), &IGToken{AccessToken: "t"}, 10)
	if err != nil || !noCaptions || len(posts) != 1 || !posts[0].NoCaption || posts[0].Kind != KindReel {
		t.Fatalf("posts %+v noCaptions %v err %v", posts, noCaptions, err)
	}
}

func TestInstagramUnauthorized(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v26.0/me", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 400, map[string]any{"error": map[string]any{"message": "Error validating access token: Session has expired", "type": "OAuthException", "code": 190, "error_subcode": 463}})
	})
	fakeHosts(t, mux)
	_, err := IGProfile(context.Background(), &IGToken{AccessToken: "t"})
	if !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("want ErrUnauthorized, got %v", err)
	}
}

func TestTransportErrorsHideTokens(t *testing.T) {
	old := Hosts
	defer func() { Hosts = old }()
	Hosts.InstagramGraph = "http://127.0.0.1:1" // nothing listens
	_, err := IGProfile(context.Background(), &IGToken{AccessToken: "SECRET-TOKEN-123"})
	if err == nil || strings.Contains(err.Error(), "SECRET-TOKEN-123") {
		t.Fatalf("token leaked or no error: %v", err)
	}
}

func TestFacebookDiscovery(t *testing.T) {
	mux := http.NewServeMux()
	var bdTokens []string
	mux.HandleFunc("GET /v26.0/oauth/access_token", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("grant_type") == "fb_exchange_token" {
			if q.Get("fb_exchange_token") != "fb-short" {
				metaErr(w, 100, "bad exchange")
				return
			}
			writeJSON(w, 200, map[string]any{"access_token": "fb-long", "token_type": "bearer", "expires_in": 5183944})
			return
		}
		if q.Get("code") != "fbcode" || q.Get("client_secret") != "fbsec" || q.Get("redirect_uri") != "https://relay.example/" {
			metaErr(w, 100, "bad code exchange")
			return
		}
		writeJSON(w, 200, map[string]any{"access_token": "fb-short", "token_type": "bearer", "expires_in": 3600})
	})
	mux.HandleFunc("GET /v26.0/me/accounts", func(w http.ResponseWriter, r *http.Request) {
		// no instagram_business_account in the list: the client asks per page
		writeJSON(w, 200, map[string]any{"data": []map[string]any{{"id": "p1", "name": "Page One", "access_token": "page-tok"}, {"id": "p2", "name": "Page Two", "access_token": "page-tok-2"}}})
	})
	mux.HandleFunc("GET /v26.0/{node}", func(w http.ResponseWriter, r *http.Request) {
		node := r.PathValue("node")
		fields := r.URL.Query().Get("fields")
		switch node {
		case "p1":
			writeJSON(w, 200, map[string]any{"id": "p1"})
		case "p2":
			writeJSON(w, 200, map[string]any{"id": "p2", "instagram_business_account": map[string]any{"id": "ig-agency", "username": "agency"}})
		case "ig-agency":
			tok := r.URL.Query().Get("access_token")
			bdTokens = append(bdTokens, tok)
			if tok == "fb-long" && strings.Contains(fields, "nobody") {
				metaErr(w, 110, "Invalid user id")
				return
			}
			if strings.Contains(fields, "profile_picture_url") || strings.Contains(fields, "view_count") {
				metaErr(w, 100, "(#100) field not public")
				return
			}
			writeJSON(w, 200, map[string]any{"business_discovery": map[string]any{
				"id": "ig-other", "username": "otherchef", "biography": "Chef 👇 #food", "website": "https://youtube.com/@otherchef", "followers_count": 5400, "media_count": 120,
				"media": map[string]any{"data": []map[string]any{
					{"id": "o1", "caption": "Pasta #pasta", "like_count": 40, "comments_count": 2, "media_type": "VIDEO", "media_product_type": "REELS", "permalink": "https://ig/p/o1", "timestamp": "2026-10-25T09:00:00+0000"},
				}},
			}, "id": "ig-agency"})
		default:
			metaErr(w, 100, "unknown node "+node)
		}
	})
	fakeHosts(t, mux)
	app := FBApp{AppID: "fbapp", AppSecret: "fbsec", RedirectURI: "https://relay.example/"}
	if u, _ := url.Parse(app.AuthURL("s")); u.Path != "/v26.0/dialog/oauth" || u.Query().Get("scope") != FBScopes {
		t.Errorf("auth url %s", u)
	}
	d, err := app.Exchange(context.Background(), "fbcode")
	if err != nil {
		t.Fatal(err)
	}
	if d.UserToken != "fb-long" || d.PageToken != "page-tok-2" || d.IGUserID != "ig-agency" || d.IGUsername != "agency" || d.PageName != "Page Two" || d.ExpiresAt == nil {
		t.Fatalf("discovery account %+v", d)
	}
	f, err := BusinessDiscovery(context.Background(), d, "@OtherChef", 25)
	if err != nil {
		t.Fatal(err)
	}
	if f.Account.Handle != "otherchef" || f.Account.Followers != 5400 || f.Account.Source != SourceDiscovery || len(f.Posts) != 1 {
		t.Fatalf("lookup %+v", f)
	}
	if p := f.Posts[0]; p.Kind != KindReel || p.Likes != 40 || !p.HasCounts || p.Source != SourceDiscovery {
		t.Errorf("post %+v", p)
	}
	if bdTokens[0] != "fb-long" {
		t.Errorf("Business Discovery must use the user token first, used %v", bdTokens)
	}
	if _, err := BusinessDiscovery(context.Background(), d, "nobody", 25); !errors.Is(err, ErrNoBusinessAccount) {
		t.Errorf("unknown handle: %v", err)
	}
	if _, err := BusinessDiscovery(context.Background(), d, "bad name)", 25); err == nil {
		t.Error("invalid handle accepted")
	}
}

func TestTikTokClient(t *testing.T) {
	mux := http.NewServeMux()
	var tokenForms []url.Values
	mux.HandleFunc("POST /v2/oauth/token/", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		tokenForms = append(tokenForms, r.PostForm)
		switch r.PostForm.Get("grant_type") {
		case "authorization_code":
			if r.PostForm.Get("code_verifier") != "verifier-1" {
				writeJSON(w, 400, map[string]any{"error": "invalid_request", "error_description": "code_verifier mismatch"})
				return
			}
			writeJSON(w, 200, map[string]any{"access_token": "act.1", "expires_in": 86400, "open_id": "oid", "refresh_expires_in": 31536000, "refresh_token": "rft.1", "scope": TTScopes, "token_type": "Bearer"})
		case "refresh_token":
			if r.PostForm.Get("refresh_token") == "dead" {
				writeJSON(w, 400, map[string]any{"error": "invalid_grant", "error_description": "Refresh token is invalid or expired."})
				return
			}
			writeJSON(w, 200, map[string]any{"access_token": "act.2", "expires_in": 86400, "open_id": "oid", "refresh_expires_in": 31536000, "refresh_token": "rft.2", "token_type": "Bearer"})
		}
	})
	mux.HandleFunc("GET /v2/user/info/", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer act.1" {
			writeJSON(w, 401, map[string]any{"data": map[string]any{}, "error": map[string]any{"code": "access_token_invalid", "message": "The access token is invalid", "log_id": "l"}})
			return
		}
		writeJSON(w, 200, map[string]any{"data": map[string]any{"user": map[string]any{"open_id": "oid", "username": "maria.cooks", "display_name": "Maria", "bio_description": "Συνταγές", "avatar_url": "https://a", "is_verified": true, "follower_count": 25000, "following_count": 10, "likes_count": 900000, "video_count": 55}},
			"error": map[string]any{"code": "ok", "message": "", "log_id": "l"}})
	})
	var cursors []any
	mux.HandleFunc("POST /v2/video/list/", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		cursors = append(cursors, body["cursor"])
		if !strings.Contains(r.URL.Query().Get("fields"), "video_description") {
			t.Errorf("fields %s", r.URL.Query().Get("fields"))
		}
		page := len(cursors)
		n := 20
		if page == 3 {
			n = 15
		}
		var vids []map[string]any
		for i := 0; i < n && i < int(body["max_count"].(float64)); i++ {
			vids = append(vids, map[string]any{"id": "v" + string(rune('a'+page)) + string(rune('a'+i)), "create_time": 1761000000 - page*100000 - i*1000,
				"video_description": "Μουσακάς #συνταγες", "duration": 31, "width": 1080, "height": 1920, "like_count": 100, "comment_count": 5, "share_count": 3, "view_count": 2000,
				"share_url": "https://www.tiktok.com/@maria.cooks/video/1"})
		}
		writeJSON(w, 200, map[string]any{"data": map[string]any{"videos": vids, "cursor": 1761000000000 - page, "has_more": page < 3},
			"error": map[string]any{"code": "ok"}})
	})
	fakeHosts(t, mux)
	app := TTApp{ClientKey: "ck", ClientSecret: "cs", RedirectURI: "http://127.0.0.1:7654/api/social/oauth/tiktok/callback"}
	tok, err := app.Exchange(context.Background(), "code-1", "verifier-1")
	if err != nil {
		t.Fatal(err)
	}
	f0 := tokenForms[0]
	for k, want := range map[string]string{"client_key": "ck", "client_secret": "cs", "code": "code-1", "grant_type": "authorization_code", "redirect_uri": app.RedirectURI, "code_verifier": "verifier-1"} {
		if f0.Get(k) != want {
			t.Errorf("token form %s = %q", k, f0.Get(k))
		}
	}
	if tok.AccessToken != "act.1" || tok.RefreshToken != "rft.1" || tok.OpenID != "oid" || time.Until(tok.RefreshExpiresAt) < 360*24*time.Hour {
		t.Errorf("token %+v", tok)
	}
	if _, err := app.Exchange(context.Background(), "code-1", "wrong"); err == nil || !strings.Contains(err.Error(), "code_verifier") {
		t.Errorf("verifier mismatch: %v", err)
	}
	// valid token: no refresh call
	if same, err := app.Refresh(context.Background(), tok); err != nil || same != tok {
		t.Fatalf("valid token refreshed: %v", err)
	}
	expired := *tok
	expired.ExpiresAt = time.Now().Add(-time.Minute)
	nt, err := app.Refresh(context.Background(), &expired)
	if err != nil || nt.AccessToken != "act.2" || nt.RefreshToken != "rft.2" {
		t.Fatalf("refresh %+v %v", nt, err)
	}
	expired.RefreshToken = "dead"
	if _, err := app.Refresh(context.Background(), &expired); !errors.Is(err, ErrUnauthorized) {
		t.Errorf("dead refresh token: %v", err)
	}

	f, err := FetchTikTok(context.Background(), tok, 50)
	if err != nil {
		t.Fatal(err)
	}
	if a := f.Account; a.Handle != "maria.cooks" || a.Followers != 25000 || a.Likes != 900000 || !a.Verified || a.Posts != 55 {
		t.Errorf("account %+v", a)
	}
	if len(f.Posts) != 50 {
		t.Fatalf("videos %d, want 50 (20+20+10)", len(f.Posts))
	}
	if cursors[0] != nil || cursors[1] == nil || len(cursors) != 3 {
		t.Errorf("cursors %v", cursors)
	}
	p := f.Posts[0]
	if p.Caption != "Μουσακάς #συνταγες" || p.DurationSec != 31 || p.Width != 1080 || !p.HasCounts || p.Views != 2000 || p.PostedAt.IsZero() {
		t.Errorf("video %+v", p)
	}
	bad := *tok
	bad.AccessToken = "nope"
	if _, err := TTUserInfo(context.Background(), &bad); !errors.Is(err, ErrUnauthorized) {
		t.Errorf("invalid token: %v", err)
	}
}

func TestParseErrorShapes(t *testing.T) {
	cases := []struct {
		body string
		code string
		auth bool
	}{
		{`{"error":{"message":"expired","type":"OAuthException","code":190,"error_subcode":463}}`, "190", true},
		{`{"error_type":"OAuthException","code":400,"error_message":"Matching code was not found"}`, "400", false},
		{`{"error":"invalid_grant","error_description":"bad"}`, "invalid_grant", true},
		{`{"error":{"code":"rate_limit_exceeded","message":"slow down","log_id":"x"}}`, "rate_limit_exceeded", false},
		{`not json`, "", false},
	}
	for _, c := range cases {
		e := parseError("x", 400, []byte(c.body))
		if e.Code != c.code || errors.Is(e, ErrUnauthorized) != c.auth {
			t.Errorf("%s: code %q auth %v", c.body, e.Code, errors.Is(e, ErrUnauthorized))
		}
	}
}
