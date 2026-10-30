package youtube

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestPKCE(t *testing.T) {
	v, c := NewPKCE()
	if len(v) < 43 || len(v) > 128 || strings.ContainsAny(v, "+/=") {
		t.Fatalf("verifier %q", v)
	}
	// RFC 7636, appendix B.
	if got := PKCEChallenge("dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"); got != "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM" {
		t.Fatalf("challenge %q", got)
	}
	if c != PKCEChallenge(v) {
		t.Fatal("challenge does not match the verifier")
	}
}

func TestInviteAuthURL(t *testing.T) {
	a := OAuthApp{ClientID: "cid", ClientSecret: "sec", RedirectURL: "https://example.github.io/site/connect.html"}
	u, err := url.Parse(a.InviteAuthURL("st1", "ch1"))
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if q.Get("state") != "st1" || q.Get("code_challenge") != "ch1" || q.Get("code_challenge_method") != "S256" ||
		q.Get("prompt") != "consent select_account" || q.Get("redirect_uri") != a.RedirectURL || q.Get("access_type") != "offline" {
		t.Fatalf("query %v", q)
	}
	for _, s := range []string{ScopeYouTubeForceSSL, ScopeAnalytics} {
		if !strings.Contains(q.Get("scope"), s) {
			t.Fatalf("scope %q misses %s", q.Get("scope"), s)
		}
	}
}

func TestExchangePKCE(t *testing.T) {
	var form url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		form, _ = url.ParseQuery(string(b))
		_, _ = io.WriteString(w, `{"access_token":"at","refresh_token":"rt","expires_in":3600,"scope":"x"}`)
	}))
	defer srv.Close()
	old := oauthTokenEndpoint
	oauthTokenEndpoint = srv.URL
	defer func() { oauthTokenEndpoint = old }()
	a := OAuthApp{ClientID: "cid", ClientSecret: "sec", RedirectURL: "https://example.github.io/site/connect.html"}
	tok, err := a.ExchangePKCE(context.Background(), " 4/0Abc ", "ver")
	if err != nil || tok.RefreshToken != "rt" {
		t.Fatalf("tok %+v err %v", tok, err)
	}
	if form.Get("code") != "4/0Abc" || form.Get("code_verifier") != "ver" || form.Get("redirect_uri") != a.RedirectURL || form.Get("client_secret") != "sec" {
		t.Fatalf("form %v", form)
	}
}

func TestParseInviteCode(t *testing.T) {
	cases := []struct {
		in, state, code string
		ok              bool
	}{
		{"AbC_12-x.4/0AeanS0Y-zz_9", "AbC_12-x", "4/0AeanS0Y-zz_9", true},
		{"  AbC.4/0Ae\nanS0Y  ", "AbC", "4/0AeanS0Y", true},
		{"https://example.github.io/site/connect.html?state=S1&code=4%2F0Ab&scope=x", "S1", "4/0Ab", true},
		{"no dot here", "", "", false},
		{".4/0Ab", "", "", false},
		{"https://example.github.io/site/connect.html?error=access_denied", "", "", false},
	}
	for _, c := range cases {
		s, code, ok := ParseInviteCode(c.in)
		if ok != c.ok || s != c.state || code != c.code {
			t.Errorf("%q: got %q %q %v", c.in, s, code, ok)
		}
	}
}
