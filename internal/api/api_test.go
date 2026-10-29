package api_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"kleos/internal/api"
	"kleos/internal/app"
	"kleos/internal/model"
)

// newServer wires the real services on a temporary data folder (no network
// calls happen unless an endpoint that reads YouTube is used).
func newServer(t *testing.T) (*httptest.Server, *app.Services) {
	t.Helper()
	dir := t.TempDir()
	svc, err := app.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { svc.Store.Close() })
	srv := api.New(api.Deps{Store: svc.Store, Settings: svc.Settings, Jobs: svc.Jobs, Hub: svc.Hub, Audit: svc.Audit,
		Discovery: svc.Disc, AI: svc.AI, Creative: svc.Creative, Links: svc.Links, HTTP: svc.HTTP, DataDir: dir,
		MediaDir: svc.MediaDir, Version: "test", BaseURL: "http://127.0.0.1:7654", StartedAt: time.Now()})
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return ts, svc
}

func call(t *testing.T, c *http.Client, method, url string, body any) (int, []byte) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, url, rd)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, data
}

func TestOpenModeBasics(t *testing.T) {
	ts, _ := newServer(t)
	c := ts.Client()
	for _, path := range []string{"/api/health", "/api/auth/me", "/api/creators", "/api/dashboard", "/api/methodology", "/api/settings", "/api/discovery/niches", "/api/ai/usage", "/api/ai/arena"} {
		if code, body := call(t, c, "GET", ts.URL+path, nil); code != 200 {
			t.Errorf("GET %s = %d %s", path, code, body)
		}
	}
	if code, _ := call(t, c, "GET", ts.URL+"/api/nope", nil); code != 404 {
		t.Errorf("unknown endpoint = %d, want 404", code)
	}
	var m struct {
		Rules []model.Rule `json:"rules"`
	}
	_, body := call(t, c, "GET", ts.URL+"/api/methodology", nil)
	_ = json.Unmarshal(body, &m)
	if len(m.Rules) < 30 {
		t.Errorf("methodology has %d rules", len(m.Rules))
	}
}

func TestSettingsSecretsAreMasked(t *testing.T) {
	ts, svc := newServer(t)
	c := ts.Client()
	code, body := call(t, c, "PUT", ts.URL+"/api/settings", map[string]any{"youtubeApiKey": "AIzaSECRET1234", "videosPerAudit": 40})
	if code != 200 {
		t.Fatalf("save settings = %d %s", code, body)
	}
	if strings.Contains(string(body), "AIzaSECRET1234") {
		t.Fatal("secret returned to the client")
	}
	if svc.Settings.Get().YouTubeAPIKey != "AIzaSECRET1234" || svc.Settings.Get().VideosPerAudit != 40 {
		t.Fatal("settings not stored")
	}
	// Sending the masked value back keeps the secret.
	call(t, c, "PUT", ts.URL+"/api/settings", map[string]any{"youtubeApiKey": "••••1234"})
	if svc.Settings.Get().YouTubeAPIKey != "AIzaSECRET1234" {
		t.Fatal("masked value overwrote the secret")
	}
}

func TestAuditContentChoice(t *testing.T) {
	ts, svc := newServer(t)
	c := ts.Client()
	if got := svc.Settings.Get().AuditContent; got != model.ContentBoth {
		t.Fatalf("default audit content = %q", got)
	}
	if code, body := call(t, c, "PUT", ts.URL+"/api/settings", map[string]any{"auditContent": "videos"}); code != 200 {
		t.Fatalf("save settings = %d %s", code, body)
	}
	if s := svc.Settings.Get(); s.AuditContent != model.ContentVideos || s.IncludeShorts {
		t.Fatalf("settings: content=%q includeShorts=%v", s.AuditContent, s.IncludeShorts)
	}

	cr := &model.Creator{ChannelID: "UCabcdefghijklmnopqrstuv", Title: "Test", Tracked: true}
	if err := svc.Store.SaveCreator(t.Context(), cr); err != nil {
		t.Fatal(err)
	}
	code, body := call(t, c, "PATCH", ts.URL+"/api/creators/"+strconv.FormatInt(cr.ID, 10), map[string]any{"auditContent": "short", "auditVideos": 12})
	if code != 200 {
		t.Fatalf("patch = %d %s", code, body)
	}
	got, _ := svc.Store.GetCreator(t.Context(), cr.ID)
	if got.AuditContent != model.ContentShorts || got.AuditVideos != 12 {
		t.Fatalf("creator plan = %q %d", got.AuditContent, got.AuditVideos)
	}
	call(t, c, "PATCH", ts.URL+"/api/creators/"+strconv.FormatInt(cr.ID, 10), map[string]any{"auditContent": "", "auditVideos": 0})
	if got, _ := svc.Store.GetCreator(t.Context(), cr.ID); got.AuditContent != "" || got.AuditVideos != 0 {
		t.Fatalf("plan not reset: %q %d", got.AuditContent, got.AuditVideos)
	}
}

func TestClipEngineEndpoints(t *testing.T) {
	ts, _ := newServer(t)
	c := ts.Client()
	// The LLM bridge is only for the engine's own token.
	for _, auth := range []string{"", "Bearer guess"} {
		req, _ := http.NewRequest("POST", ts.URL+"/api/internal/llm", strings.NewReader(`{"prompt":"hi"}`))
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("bridge with %q = %d, want 401", auth, resp.StatusCode)
		}
	}
	code, body := call(t, c, "GET", ts.URL+"/api/clipengine", nil)
	if code != 200 || !strings.Contains(string(body), `"installed":false`) {
		t.Errorf("status = %d %s", code, body)
	}
	if code, _ := call(t, c, "POST", ts.URL+"/api/clipengine/start", map[string]any{}); code != http.StatusBadRequest {
		t.Errorf("start without install = %d, want 400", code)
	}
	code, body = call(t, c, "GET", ts.URL+"/api/clips/status", nil)
	if code != 200 || !strings.Contains(string(body), `"engine":"external"`) {
		t.Errorf("clips status = %d %s", code, body)
	}
}

func TestScorePreviewWithoutChannel(t *testing.T) {
	ts, _ := newServer(t)
	title := "Εύκολος μουσακάς: η συνταγή της γιαγιάς σε 30 λεπτά"
	code, body := call(t, ts.Client(), "POST", ts.URL+"/api/score/preview", map[string]any{"title": title, "description": "Σήμερα φτιάχνουμε μουσακά.", "tags": []string{"μουσακάς", "mousakas"}})
	if code != 200 {
		t.Fatalf("preview = %d %s", code, body)
	}
	var sc model.VideoScores
	_ = json.Unmarshal(body, &sc)
	if sc.Title.Score < 1 || sc.Title.Score > 10 || len(sc.Title.Checks) == 0 {
		t.Fatalf("unexpected title score %+v", sc.Title)
	}
}

func TestTeamModeRequiresSignIn(t *testing.T) {
	ts, _ := newServer(t)
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar}
	// First account (allowed in open mode) turns on sign-in and signs in.
	code, body := call(t, c, "POST", ts.URL+"/api/team/users", map[string]any{"name": "Admin", "email": "a@b.gr", "password": "secret1"})
	if code != 200 {
		t.Fatalf("create user = %d %s", code, body)
	}
	if code, _ := call(t, c, "GET", ts.URL+"/api/creators", nil); code != 200 {
		t.Fatalf("first admin must stay signed in, got %d", code)
	}
	anon := ts.Client()
	if code, _ := call(t, anon, "GET", ts.URL+"/api/creators", nil); code != 401 {
		t.Fatalf("anonymous request = %d, want 401", code)
	}
	_, body = call(t, c, "POST", ts.URL+"/api/tokens", map[string]any{"name": "mcp"})
	var tok struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(body, &tok)
	req, _ := http.NewRequest("GET", ts.URL+"/api/creators", nil)
	req.Header.Set("Authorization", "Bearer "+tok.Token)
	resp, err := anon.Do(req)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("token request failed: %v %v", err, resp.StatusCode)
	}
	resp.Body.Close()
}

func TestCSVExport(t *testing.T) {
	ts, svc := newServer(t)
	cr := &model.Creator{ChannelID: "UCtest", Title: "Δοκιμή", Emails: []string{"hi@test.gr"}}
	if err := svc.Store.SaveCreator(t.Context(), cr); err != nil {
		t.Fatal(err)
	}
	code, body := call(t, ts.Client(), "GET", ts.URL+"/api/export/creators.csv", nil)
	if code != 200 || !strings.Contains(string(body), "Δοκιμή") || !strings.Contains(string(body), "hi@test.gr") {
		t.Fatalf("csv = %d %s", code, body)
	}
}

func TestTunnelVisitorsNeverGetLocalAdmin(t *testing.T) {
	ts, _ := newServer(t)
	req, _ := http.NewRequest("GET", ts.URL+"/api/creators", nil)
	req.Header.Set("Cf-Connecting-Ip", "203.0.113.7") // as Cloudflare Tunnel sends it
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("tunnel request without accounts = %d, want 401", resp.StatusCode)
	}
	// The same request made directly on the machine stays open.
	if code, _ := call(t, ts.Client(), "GET", ts.URL+"/api/creators", nil); code != 200 {
		t.Fatalf("local request = %d, want 200", code)
	}
}

func TestClipEngineProxyPaths(t *testing.T) {
	ts, _ := newServer(t)
	c := ts.Client()
	// Paths outside clips/{id} and jobs/{id} are refused before any engine call.
	for _, p := range []string{"health", "clips", "clips/abc/project", "../settings", "clips/1/../../x", "settings/keys"} {
		code, _ := call(t, c, "GET", ts.URL+"/api/clipengine/x/"+p, nil)
		if code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", p, code)
		}
	}
	// A valid path without an engine in this build answers 503.
	if code, _ := call(t, c, "GET", ts.URL+"/api/clipengine/x/clips/12/project", nil); code != http.StatusServiceUnavailable {
		t.Errorf("valid path without engine = %d, want 503", code)
	}
}
