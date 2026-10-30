package api_test

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"time"

	"kleos/internal/model"
	"kleos/internal/youtube"
)

func TestYouTubeInvites(t *testing.T) {
	ts, svc := newServer(t)
	c := ts.Client()

	// Without an OAuth client the invite cannot be made.
	if code, body := call(t, c, "POST", ts.URL+"/api/youtube/invites", map[string]any{"lang": "el"}); code != 400 || !strings.Contains(string(body), "Settings → Publishing") {
		t.Fatalf("invite without client = %d %s", code, body)
	}
	if code, body := call(t, c, "PUT", ts.URL+"/api/settings", map[string]any{"googleClientId": "123-abc.apps.googleusercontent.com", "googleClientSecret": "GOCSPX-test"}); code != 200 {
		t.Fatalf("settings = %d %s", code, body)
	}
	cr := &model.Creator{ChannelID: "UCabcdefghijklmnopqrstuv", Title: "Maria", Tracked: true}
	if err := svc.Store.SaveCreator(t.Context(), cr); err != nil {
		t.Fatal(err)
	}
	code, body := call(t, c, "POST", ts.URL+"/api/youtube/invites", map[string]any{"creatorId": cr.ID, "lang": "el"})
	if code != 200 {
		t.Fatalf("create = %d %s", code, body)
	}
	var out struct {
		Invite  model.YouTubeInvite `json:"invite"`
		Link    string              `json:"link"`
		Message string              `json:"message"`
	}
	_ = json.Unmarshal(body, &out)
	page := "https://grmortis-create.github.io/kleos-studio-site/connect.html"
	if !strings.HasPrefix(out.Link, page+"#") || out.Invite.CreatorName != "Maria" || !strings.Contains(out.Message, out.Link) || !strings.Contains(out.Message, "Γεια σου Maria!") {
		t.Fatalf("invite %+v link %s", out.Invite, out.Link)
	}
	if strings.Contains(string(body), "GOCSPX") {
		t.Fatal("the client secret must never be in the invite")
	}
	if len(out.Link) > 400 {
		t.Fatalf("the invite link must stay short: %d characters", len(out.Link))
	}
	frag, _ := url.ParseQuery(strings.SplitN(out.Link, "#", 2)[1])
	if frag.Get("c") != "123-abc.apps.googleusercontent.com" || frag.Get("s") != out.Invite.ID || len(frag.Get("p")) != 43 || frag.Get("l") != "el" || frag.Get("n") != "Maria" {
		t.Fatalf("fragment %v", frag)
	}
	// Build the sign-in address as connect.html does and compare it with the
	// address of the Go code: the scope letters and every parameter must match.
	letters := map[rune]string{'y': youtube.ScopeYouTubeForceSSL, 'a': youtube.ScopeAnalytics, 'r': youtube.ScopeYouTubeRead}
	var scopes []string
	for _, k := range frag.Get("sc") {
		scopes = append(scopes, letters[k])
	}
	page2 := url.Values{
		"client_id": {frag.Get("c")}, "redirect_uri": {page}, "response_type": {"code"}, "scope": {strings.Join(scopes, " ")},
		"access_type": {"offline"}, "prompt": {"consent select_account"}, "include_granted_scopes": {"true"},
		"state": {frag.Get("s")}, "code_challenge": {frag.Get("p")}, "code_challenge_method": {"S256"},
	}
	goURL, _ := url.Parse(youtube.OAuthApp{ClientID: frag.Get("c"), RedirectURL: page}.InviteAuthURL(frag.Get("s"), frag.Get("p")))
	if got := goURL.Query().Encode(); got != page2.Encode() {
		t.Fatalf("connect.html and Go build different sign-in addresses:\n go:   %s\n page: %s", got, page2.Encode())
	}

	// The list shows it; bad and foreign codes are refused with clear errors.
	_, body = call(t, c, "GET", ts.URL+"/api/youtube/invites", nil)
	if !strings.Contains(string(body), out.Invite.ID) || strings.Contains(string(body), "verifier") {
		t.Fatalf("list %s", body)
	}
	if code, body := call(t, c, "POST", ts.URL+"/api/youtube/invites/complete", map[string]any{"code": "no-dot"}); code != 400 {
		t.Fatalf("bad code = %d %s", code, body)
	}
	if code, body := call(t, c, "POST", ts.URL+"/api/youtube/invites/complete", map[string]any{"code": "unknownstate.4/0Abc"}); code != 404 {
		t.Fatalf("foreign code = %d %s", code, body)
	}
	old := model.YouTubeInvite{ID: "expiredinvite", CreatedAt: time.Now().Add(-30 * 24 * time.Hour), ExpiresAt: time.Now().Add(-time.Hour)}
	if err := svc.Store.SaveYouTubeInvite(t.Context(), &old, "verifier-x"); err != nil {
		t.Fatal(err)
	}
	if code, body := call(t, c, "POST", ts.URL+"/api/youtube/invites/complete", map[string]any{"code": "expiredinvite.4/0Abc"}); code != 400 || !strings.Contains(string(body), "expired") {
		t.Fatalf("expired invite = %d %s", code, body)
	}
	// The verifier is stored sealed and read back.
	if _, v, err := svc.Store.GetYouTubeInvite(t.Context(), "expiredinvite"); err != nil || v != "verifier-x" {
		t.Fatalf("verifier %q err %v", v, err)
	}

	// Cancel.
	if code, _ := call(t, c, "DELETE", ts.URL+"/api/youtube/invites/"+out.Invite.ID, nil); code != 200 {
		t.Fatalf("delete = %d", code)
	}
	if code, _ := call(t, c, "POST", ts.URL+"/api/youtube/invites/complete", map[string]any{"code": out.Invite.ID + ".4/0Abc"}); code != 404 {
		t.Fatalf("cancelled invite = %d, want 404", code)
	}
}
