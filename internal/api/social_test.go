package api_test

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"kleos/internal/app"
	"kleos/internal/model"
	"kleos/internal/social"
)

type socialPayload struct {
	CreatorID int64 `json:"creatorId"`
	Platforms map[string]struct {
		Account *social.Account `json:"account"`
		Posts   []social.Post   `json:"posts"`
		Report  *social.Report  `json:"report"`
	} `json:"platforms"`
	Status   map[string]json.RawMessage `json:"status"`
	Warnings []string                   `json:"warnings"`
}

func socialCreator(t *testing.T, svc *app.Services) *model.Creator {
	t.Helper()
	c := &model.Creator{ChannelID: "UCsocialtest000000000000", Title: "Maria Cooks", Handle: "@maria.cooks", Tracked: true, Category: "food",
		Keywords: []string{"συνταγές"}, Socials: model.SocialProfile{"instagram": "https://www.instagram.com/maria.cooks"}}
	if err := svc.Store.SaveCreator(t.Context(), c); err != nil {
		t.Fatal(err)
	}
	return c
}

func tiktokJSON() []byte {
	b, _ := json.Marshal(map[string]any{
		"Profile": map[string]any{"Profile Info": map[string]any{"ProfileMap": map[string]any{"userName": "maria.cooks", "bioDescription": "Συνταγές 👇", "followerCount": 3000, "emailAddress": "private@example.com"}}},
		"Post": map[string]any{"Posts": map[string]any{"VideoList": []any{
			map[string]any{"Date": "2026-10-20 10:00:00", "Link": "https://www.tiktokv.com/share/video/7412345678901234567/", "Likes": "152", "Title": "Μουσακάς συνταγή #συνταγες #μουσακας"},
		}}},
		"Direct Message": map[string]any{"Direct Messages": map[string]any{"ChatHistory": map[string]any{"Chat History with bob:": []any{map[string]any{"Content": "private DM"}}}}},
	})
	return b
}

func TestSocialSettingsSecretsMasked(t *testing.T) {
	ts, svc := newServer(t)
	c := ts.Client()
	code, body := call(t, c, "PUT", ts.URL+"/api/settings", map[string]any{"instagramAppId": " 123 ", "instagramAppSecret": "igsecret-9999",
		"facebookAppId": "fb1", "facebookAppSecret": "fbsecret-8888", "tiktokClientKey": "ck1", "tiktokClientSecret": "ttsecret-7777", "socialRedirectUrl": "https://relay.example/kleos/"})
	if code != 200 {
		t.Fatalf("save = %d %s", code, body)
	}
	for _, secret := range []string{"igsecret-9999", "fbsecret-8888", "ttsecret-7777"} {
		if strings.Contains(string(body), secret) {
			t.Fatalf("secret %s returned to the client", secret)
		}
	}
	var pub map[string]any
	_ = json.Unmarshal(body, &pub)
	if pub["hasInstagramApp"] != true || pub["hasFacebookApp"] != true || pub["hasTiktokApp"] != true || pub["instagramAppSecret"] != "••••9999" {
		t.Errorf("public settings %v", pub)
	}
	set := svc.Settings.Get()
	if set.InstagramAppID != "123" || set.InstagramAppSecret != "igsecret-9999" || set.SocialRedirectURL != "https://relay.example/kleos/" {
		t.Errorf("stored %+v", set)
	}
	var raw string
	_ = svc.Store.DB().QueryRow("SELECT value FROM settings WHERE key = 'app'").Scan(&raw)
	if strings.Contains(raw, "igsecret-9999") || strings.Contains(raw, "ttsecret-7777") {
		t.Fatal("secret stored in clear text")
	}
	call(t, c, "PUT", ts.URL+"/api/settings", map[string]any{"tiktokClientSecret": "••••7777"})
	if svc.Settings.Get().TikTokClientSecret != "ttsecret-7777" {
		t.Fatal("masked value overwrote the secret")
	}
}

func TestSocialImportReadEditDelete(t *testing.T) {
	ts, svc := newServer(t)
	c := ts.Client()
	cr := socialCreator(t, svc)
	base := ts.URL + "/api/creators/" + strconv.FormatInt(cr.ID, 10) + "/social"

	// JSON + base64 (TikTok)
	code, body := call(t, c, "POST", base+"/import", map[string]any{"filename": "user_data_tiktok.json", "data": base64.StdEncoding.EncodeToString(tiktokJSON())})
	if code != 200 {
		t.Fatalf("import = %d %s", code, body)
	}
	if strings.Contains(string(body), "private") {
		t.Fatal("private export data returned")
	}
	var p socialPayload
	_ = json.Unmarshal(body, &p)
	tt := p.Platforms["tiktok"]
	if tt.Account == nil || tt.Account.Handle != "maria.cooks" || tt.Account.Source != social.SourceImport || len(tt.Posts) != 1 || tt.Report == nil || len(tt.Report.Elements) != 9 {
		t.Fatalf("tiktok after import: %s", body)
	}
	// the wrong platform is refused
	code, _ = call(t, c, "POST", base+"/import?platform=instagram", map[string]any{"filename": "user_data_tiktok.json", "data": base64.StdEncoding.EncodeToString(tiktokJSON())})
	if code != 400 {
		t.Errorf("TikTok file as Instagram = %d", code)
	}

	// multipart ZIP (Instagram)
	var zbuf bytes.Buffer
	zw := zip.NewWriter(&zbuf)
	w, _ := zw.Create("instagram-maria/personal_information/personal_information/personal_information.json")
	_, _ = w.Write([]byte(`{"profile_user":[{"string_map_data":{"Username":{"value":"maria.cooks"},"Bio":{"value":"Συνταγές κάθε εβδομάδα 👇"},"Website":{"value":"https://youtube.com/@maria.cooks"}}}]}`))
	w, _ = zw.Create("instagram-maria/your_instagram_activity/media/posts_1.json")
	_, _ = w.Write([]byte(`[{"media":[{"uri":"media/posts/1.mp4","creation_timestamp":1761000000,"title":"Γεμιστά συνταγή #συνταγες"}]}]`))
	_ = zw.Close()
	var mb bytes.Buffer
	mw := multipart.NewWriter(&mb)
	fw, _ := mw.CreateFormFile("file", "instagram-export.zip")
	_, _ = fw.Write(zbuf.Bytes())
	_ = mw.Close()
	req, _ := http.NewRequest("POST", base+"/import", &mb)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("multipart import = %d %s", resp.StatusCode, body)
	}
	p = socialPayload{}
	_ = json.Unmarshal(body, &p)
	ig := p.Platforms["instagram"]
	if ig.Account == nil || ig.Account.Website != "https://youtube.com/@maria.cooks" || len(ig.Posts) != 1 || ig.Posts[0].Kind != social.KindReel {
		t.Fatalf("instagram after import: %s", body)
	}

	// manual edits
	code, body = call(t, c, "PATCH", base+"/instagram", map[string]any{"followers": 12000, "accountType": "creator", "displayName": "Maria | Συνταγές",
		"posts": []map[string]any{{"id": ig.Posts[0].ID, "likes": 90, "comments": 4}, {"caption": "Νέα συνταγή #συνταγες", "kind": "image"}}})
	if code != 200 {
		t.Fatalf("patch = %d %s", code, body)
	}
	p = socialPayload{}
	_ = json.Unmarshal(body, &p)
	ig = p.Platforms["instagram"]
	if ig.Account.Followers != 12000 || ig.Account.AccountType != social.TypeCreator || len(ig.Posts) != 2 || len(ig.Account.Manual) == 0 {
		t.Fatalf("after patch: %+v posts %d", ig.Account, len(ig.Posts))
	}
	var edited social.Post
	for _, x := range ig.Posts {
		if x.ID == ig.Posts[0].ID || x.Likes == 90 {
			edited = x
		}
	}
	if edited.Likes != 90 || !edited.HasCounts {
		t.Errorf("post counts not saved: %+v", ig.Posts)
	}
	if code, _ := call(t, c, "PATCH", base+"/instagram", map[string]any{"bio": strings.Repeat("x", 301)}); code != 400 {
		t.Errorf("too long bio = %d", code)
	}
	if code, _ := call(t, c, "PATCH", base+"/tiktok", map[string]any{"accountType": "robot"}); code != 400 {
		t.Errorf("bad account type = %d", code)
	}
	if code, _ := call(t, c, "PATCH", base+"/youtube", map[string]any{"bio": "x"}); code != 400 {
		t.Errorf("unknown platform = %d", code)
	}

	// read
	code, body = call(t, c, "GET", base, nil)
	if code != 200 || !strings.Contains(string(body), `"redirectUri"`) {
		t.Fatalf("read = %d %s", code, body)
	}

	// look-ups: TikTok has none, Instagram needs the agency account
	if code, body := call(t, c, "POST", base+"/discover", map[string]any{"platform": "tiktok", "handle": "x"}); code != 400 || !strings.Contains(string(body), "no official way") {
		t.Errorf("tiktok discover = %d %s", code, body)
	}
	if code, body := call(t, c, "POST", base+"/discover", map[string]any{"platform": "instagram", "handle": "x"}); code != 400 || !strings.Contains(string(body), "Settings") {
		t.Errorf("instagram discover without account = %d %s", code, body)
	}
	// refresh without a connection or look-up account fails in the job, not the request
	if code, _ := call(t, c, "POST", base+"/tiktok/refresh", nil); code != 200 {
		t.Errorf("refresh = %d", code)
	}
	if code, _ := call(t, c, "POST", base+"/instagram/rewrite", map[string]any{"target": "nope"}); code != 400 {
		t.Errorf("bad rewrite target = %d", code)
	}
	if code, _ := call(t, c, "POST", base+"/instagram/rewrite", map[string]any{"target": "caption", "postId": "missing"}); code != 404 {
		t.Errorf("rewrite of a missing post = %d", code)
	}

	// remove
	code, body = call(t, c, "DELETE", base+"/tiktok?purge=1", nil)
	p = socialPayload{}
	_ = json.Unmarshal(body, &p)
	if code != 200 || p.Platforms["tiktok"].Account != nil {
		t.Fatalf("purge = %d %s", code, body)
	}

	if code, body := call(t, c, "GET", ts.URL+"/api/social/methodology", nil); code != 200 || strings.Count(string(body), `"id"`) < 30 {
		t.Errorf("methodology = %d", code)
	}
}

// fakeInstagram serves the Instagram Login endpoints the connect flow uses.
func fakeInstagram(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /oauth/access_token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.PostForm.Get("code") != "good-code" {
			w.WriteHeader(400)
			_, _ = io.WriteString(w, `{"error_type":"OAuthException","code":400,"error_message":"Matching code was not found"}`)
			return
		}
		_, _ = io.WriteString(w, `{"access_token":"short","user_id":"1784","permissions":"instagram_business_basic"}`)
	})
	mux.HandleFunc("GET /access_token", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"access_token":"long-token-SECRET","token_type":"bearer","expires_in":5184000}`)
	})
	mux.HandleFunc("GET /v26.0/me", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"user_id":"1784","username":"maria.cooks","name":"Maria","account_type":"MEDIA_CREATOR","followers_count":9000,"media_count":1,"biography":"Συνταγές 👇","website":"https://youtube.com/@maria.cooks"}`)
	})
	mux.HandleFunc("GET /v26.0/me/media", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"data":[{"id":"m1","caption":"Γεμιστά #συνταγες","media_type":"VIDEO","media_product_type":"REELS","timestamp":"2026-10-20T10:00:00+0000","like_count":40,"comments_count":2}]}`)
	})
	mux.HandleFunc("GET /v26.0/{id}/insights", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"data":[{"name":"reach","period":"lifetime","values":[{"value":1000}]},{"name":"shares","period":"lifetime","values":[{"value":5}]}]}`)
	})
	srv := httptest.NewServer(mux)
	old := social.Hosts
	social.Hosts.InstagramWWW, social.Hosts.InstagramAPI, social.Hosts.InstagramGraph = srv.URL, srv.URL, srv.URL
	t.Cleanup(func() { social.Hosts = old; srv.Close() })
}

func noRedirect(c *http.Client) *http.Client {
	n := *c
	n.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &n
}

func TestSocialOAuthConnect(t *testing.T) {
	fakeInstagram(t)
	ts, svc := newServer(t)
	c := noRedirect(ts.Client())
	cr := socialCreator(t, svc)
	id := strconv.FormatInt(cr.ID, 10)

	// not configured: back to the creator with an error
	resp, err := c.Get(ts.URL + "/api/social/oauth/instagram/start?creatorId=" + id)
	if err != nil {
		t.Fatal(err)
	}
	if loc := resp.Header.Get("Location"); resp.StatusCode != 302 || !strings.HasPrefix(loc, "/creators/"+id+"?") || !strings.Contains(loc, "error=") {
		t.Fatalf("unconfigured start: %d %s", resp.StatusCode, loc)
	}
	if _, err := svc.Settings.Update(json.RawMessage(`{"instagramAppId":"app1","instagramAppSecret":"sec1","socialRedirectUrl":"https://relay.example/ig/","tiktokClientKey":"ck","tiktokClientSecret":"cs"}`)); err != nil {
		t.Fatal(err)
	}
	resp, _ = c.Get(ts.URL + "/api/social/oauth/instagram/start?creatorId=" + id)
	dest, _ := url.Parse(resp.Header.Get("Location"))
	if resp.StatusCode != 302 || dest.Path != "/oauth/authorize" {
		t.Fatalf("start: %d %s", resp.StatusCode, dest)
	}
	q := dest.Query()
	if q.Get("redirect_uri") != "https://relay.example/ig/" || q.Get("client_id") != "app1" {
		t.Errorf("dialog params %v", q)
	}
	// the relay reads the local callback from the state payload
	payload, _, _ := strings.Cut(q.Get("state"), ".")
	raw, _ := base64.RawURLEncoding.DecodeString(payload)
	var st social.State
	_ = json.Unmarshal(raw, &st)
	if st.Return != ts.URL+"/api/social/oauth/instagram/callback" || !social.LoopbackReturn(st.Return) || st.CreatorID != cr.ID {
		t.Errorf("state %+v", st)
	}

	// a forged state is refused
	resp, _ = c.Get(ts.URL + "/api/social/oauth/instagram/callback?code=good-code&state=" + url.QueryEscape(payload+".forged"))
	if loc := resp.Header.Get("Location"); !strings.Contains(loc, "error=") {
		t.Errorf("forged state accepted: %s", loc)
	}
	// the real callback (as the relay forwards it)
	resp, _ = c.Get(ts.URL + "/api/social/oauth/instagram/callback?code=good-code&state=" + url.QueryEscape(q.Get("state")))
	loc := resp.Header.Get("Location")
	if resp.StatusCode != 302 || !strings.Contains(loc, "connected=%40maria.cooks") || !strings.Contains(loc, "tab=social") {
		t.Fatalf("callback: %d %s", resp.StatusCode, loc)
	}
	// the state is single-use
	resp, _ = c.Get(ts.URL + "/api/social/oauth/instagram/callback?code=good-code&state=" + url.QueryEscape(q.Get("state")))
	if !strings.Contains(resp.Header.Get("Location"), "error=") {
		t.Error("state used twice")
	}
	var token string
	_ = svc.Store.DB().QueryRow("SELECT token FROM social_accounts WHERE creator_id = ? AND platform = 'instagram'", cr.ID).Scan(&token)
	if !strings.HasPrefix(token, "enc:v1:") || strings.Contains(token, "long-token-SECRET") {
		t.Fatalf("token not sealed: %q", token)
	}
	// the refresh job reads the posts and insights
	deadline := time.Now().Add(5 * time.Second)
	var p socialPayload
	for time.Now().Before(deadline) {
		_, body := call(t, ts.Client(), "GET", ts.URL+"/api/creators/"+id+"/social", nil)
		p = socialPayload{}
		_ = json.Unmarshal(body, &p)
		if ig := p.Platforms["instagram"]; len(ig.Posts) > 0 && ig.Posts[0].HasInsights {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	ig := p.Platforms["instagram"]
	if ig.Account == nil || !ig.Account.Connected || ig.Account.Followers != 9000 || len(ig.Posts) != 1 || ig.Posts[0].Reach != 1000 {
		t.Fatalf("connected account %+v posts %+v", ig.Account, ig.Posts)
	}
	waitJobs(t, svc)

	// TikTok: PKCE challenge in hex on the loopback redirect
	resp, _ = c.Get(ts.URL + "/api/social/oauth/tiktok/start?creatorId=" + id)
	dest, _ = url.Parse(resp.Header.Get("Location"))
	tq := dest.Query()
	if dest.Path != "/v2/auth/authorize/" || len(tq.Get("code_challenge")) != 64 || tq.Get("code_challenge_method") != "S256" || tq.Get("redirect_uri") != ts.URL+"/api/social/oauth/tiktok/callback" {
		t.Errorf("tiktok start %s", dest)
	}
	// the denial comes back as an error
	resp, _ = c.Get(ts.URL + "/api/social/oauth/tiktok/callback?error=access_denied&error_description=User+cancelled&state=" + url.QueryEscape(tq.Get("state")))
	if loc := resp.Header.Get("Location"); !strings.Contains(loc, "error=TikTok+said") {
		t.Errorf("denied: %s", loc)
	}

	// disconnect keeps the data, drops the token
	code, body := call(t, ts.Client(), "DELETE", ts.URL+"/api/creators/"+id+"/social/instagram", nil)
	p = socialPayload{}
	_ = json.Unmarshal(body, &p)
	if code != 200 || p.Platforms["instagram"].Account == nil || p.Platforms["instagram"].Account.Connected {
		t.Fatalf("disconnect = %d %s", code, body)
	}
	if _, err := svc.Store.SocialToken(t.Context(), cr.ID, "instagram"); err == nil {
		t.Error("token kept after disconnect")
	}

	code, body = call(t, ts.Client(), "GET", ts.URL+"/api/social/status", nil)
	var status struct {
		Instagram struct {
			Configured  bool   `json:"configured"`
			RedirectURI string `json:"redirectUri"`
			ViaRelay    bool   `json:"viaRelay"`
		} `json:"instagram"`
	}
	_ = json.Unmarshal(body, &status)
	if code != 200 || !status.Instagram.Configured || !status.Instagram.ViaRelay || status.Instagram.RedirectURI != "https://relay.example/ig/" {
		t.Errorf("status = %d %s", code, body)
	}
}

// waitJobs waits until no job is running (background work must not outlive
// the fake servers).
func waitJobs(t *testing.T, svc *app.Services) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		busy := false
		jobs, _ := svc.Store.ListJobs(t.Context(), 20)
		for _, j := range jobs {
			if j.Status == model.JobQueued || j.Status == model.JobRunning {
				busy = true
			}
		}
		if !busy {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}
