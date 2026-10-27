package analysis

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"kleos/internal/model"
)

// fakeWeb answers for every host (the transport below routes all requests
// to it) and switches on r.Host + path.
type fakeWeb struct {
	mu   sync.Mutex
	hits map[string]int
}

func (f *fakeWeb) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	host := strings.TrimPrefix(r.Host, "www.")
	key := r.Method + " " + host + r.URL.Path
	f.mu.Lock()
	f.hits[key]++
	f.mu.Unlock()
	if r.Header.Get("Cookie") != "" {
		http.Error(w, "cookie sent", http.StatusTeapot)
		return
	}
	if !strings.HasPrefix(r.Header.Get("User-Agent"), "Mozilla/5.0") || !strings.HasPrefix(r.Header.Get("Accept-Language"), "el") {
		http.Error(w, "bad headers", http.StatusBadRequest)
		return
	}
	switch host + r.URL.Path {
	case "site.test/ok":
		fmt.Fprint(w, "hello")
	case "site.test/head405":
		if r.Method == http.MethodHead {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		fmt.Fprint(w, "get works")
	case "site.test/missing":
		http.NotFound(w, r)
	case "site.test/loop":
		http.Redirect(w, r, "/loop", http.StatusFound)
	case "site.test/cookie":
		http.SetCookie(w, &http.Cookie{Name: "session", Value: "x"})
		http.Redirect(w, r, "/ok", http.StatusFound)
	case "site.test/cf":
		w.Header().Set("Server", "cloudflare")
		w.WriteHeader(http.StatusForbidden)
	case "site.test/busy":
		w.WriteHeader(http.StatusTooManyRequests)
	case "site.test/slow":
		select {
		case <-time.After(3 * time.Second):
		case <-r.Context().Done():
		}
	case "instagram.com/ghost/":
		fmt.Fprint(w, `<html><head><title>Page Not Found &bull; Instagram</title></head></html>`)
	case "instagram.com/shell/":
		fmt.Fprint(w, `<html><head><title>Instagram</title></head><script>{"polarisRouteConfig":{"pageID":"httpErrorPage"}}</script></html>`)
	case "instagram.com/walled/":
		http.Redirect(w, r, "https://www.instagram.com/accounts/login/?next=%2Fwalled%2F", http.StatusFound)
	case "instagram.com/accounts/login/":
		fmt.Fprint(w, `<title>Login • Instagram</title>`)
	case "tiktok.com/@ghost":
		fmt.Fprint(w, strings.Repeat("x", 400<<10)) // marker beyond 256 KB, like the real page
		fmt.Fprint(w, `"webapp.user-detail":{"statusCode":10221,"statusMsg":"user banned"}`)
	case "tiktok.com/@real":
		fmt.Fprint(w, `<title>TikTok</title> Couldn&#x27;t find this account (i18n string) "webapp.user-detail":{"userInfo":{"user":{}}},"statusCode":0`)
	case "facebook.com/somepage":
		w.WriteHeader(http.StatusBadRequest)
	case "facebook.com/gone":
		fmt.Fprint(w, `<title>Facebook</title><div>This content isn't available right now</div><p>The link you followed may be broken</p>`)
	case "x.com/ghost":
		http.NotFound(w, r)
	case "linkedin.com/in/someone":
		w.WriteHeader(999)
	case "youtube.com/watch", "youtu.be/AAAAAAAAAAA", "youtu.be/BBBBBBBBBBB",
		"youtube.com/channel/UCxxxxxxxxxxxxxxxxxxxxxx", "youtube.com/channel/UC_x5XG1OV2P6uZZ5FSM9Ttw":
		fmt.Fprint(w, "<title>YouTube</title>")
	case "youtube.com/oembed":
		u, _ := url.Parse(r.URL.Query().Get("url"))
		switch u.Query().Get("v") {
		case "AAAAAAAAAAA":
			fmt.Fprint(w, `{"title":"ok"}`)
		case "PPPPPPPPPPP":
			w.WriteHeader(http.StatusUnauthorized)
		default:
			http.NotFound(w, r)
		}
	case "youtube.com/feeds/videos.xml":
		if r.URL.Query().Get("channel_id") == "UC_x5XG1OV2P6uZZ5FSM9Ttw" {
			fmt.Fprint(w, "<feed/>")
			return
		}
		http.NotFound(w, r)
	default:
		if strings.HasPrefix(host+r.URL.Path, "site.test/redir/") {
			n, _ := strconv.Atoi(strings.TrimPrefix(r.URL.Path, "/redir/"))
			if n <= 0 {
				fmt.Fprint(w, "landed")
				return
			}
			http.Redirect(w, r, "/redir/"+strconv.Itoa(n-1), http.StatusMovedPermanently)
			return
		}
		http.NotFound(w, r)
	}
}

func (f *fakeWeb) count(key string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.hits[key]
}

// routeAll sends every request to the test server, keeping the Host.
type routeAll struct {
	target *url.URL
	base   http.RoundTripper
}

func (rt routeAll) RoundTrip(r *http.Request) (*http.Response, error) {
	r2 := r.Clone(r.Context())
	r2.Host = r.URL.Host
	r2.URL.Scheme = rt.target.Scheme
	r2.URL.Host = rt.target.Host
	resp, err := rt.base.RoundTrip(r2)
	if resp != nil {
		resp.Request = r // like a real transport: the response belongs to the caller's request
	}
	return resp, err
}

func newTestChecker(t *testing.T) (*LinkChecker, *fakeWeb) {
	t.Helper()
	fw := &fakeWeb{hits: map[string]int{}}
	srv := httptest.NewServer(fw)
	t.Cleanup(srv.Close)
	target, _ := url.Parse(srv.URL)
	jar := &recordingJar{}
	client := &http.Client{Transport: routeAll{target, http.DefaultTransport}, Jar: jar}
	return NewLinkChecker(client), fw
}

// recordingJar would leak cookies if the checker kept the caller's jar.
type recordingJar struct {
	mu      sync.Mutex
	cookies []*http.Cookie
}

func (j *recordingJar) SetCookies(_ *url.URL, cs []*http.Cookie) {
	j.mu.Lock()
	j.cookies = append(j.cookies, cs...)
	j.mu.Unlock()
}

func (j *recordingJar) Cookies(*url.URL) []*http.Cookie {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.cookies
}

func TestLinkChecker(t *testing.T) {
	l, fw := newTestChecker(t)
	tests := []struct {
		url       string
		ok        bool
		status    int
		errSub    string
		redirects int
	}{
		{"https://site.test/ok", true, 200, "", 0},
		{"site.test/ok", true, 200, "", 0}, // bare domain gets https://
		{"https://site.test/head405", true, 200, "", 0},
		{"https://site.test/missing", false, 404, "HTTP 404", 0},
		{"https://site.test/redir/3", true, 200, "", 3},
		{"https://site.test/redir/10", true, 200, "", 10},
		{"https://site.test/redir/11", false, 0, "too many redirects", 0},
		{"https://site.test/loop", false, 0, "too many redirects", 0},
		{"https://site.test/cookie", true, 200, "", 1},
		{"https://site.test/cf", true, 403, LinkUnverifiable, 0},
		{"https://site.test/busy", true, 429, LinkRateLimited, 0},
		{"https://www.instagram.com/ghost/", false, 404, "page not found", 0},
		{"https://www.instagram.com/shell/", true, 200, LinkUnverifiable, 0},
		{"https://www.instagram.com/walled/", true, 200, LinkLoginWall, 1},
		{"https://www.tiktok.com/@ghost", false, 404, "TikTok", 0},
		{"https://www.tiktok.com/@real", true, 200, "", 0},
		{"https://www.facebook.com/somepage", true, 400, LinkUnverifiable, 0},
		{"https://www.facebook.com/gone", false, 404, "the link you followed", 0},
		{"https://x.com/ghost", false, 404, "HTTP 404", 0},
		{"https://www.linkedin.com/in/someone", true, 999, LinkUnverifiable, 0},
		{"https://www.youtube.com/watch?v=AAAAAAAAAAA", true, 200, "", 0},
		{"https://youtu.be/BBBBBBBBBBB", false, 404, "does not exist", 0},
		{"https://www.youtube.com/watch?v=PPPPPPPPPPP", true, 200, "private", 0},
		{"https://www.youtube.com/channel/UCxxxxxxxxxxxxxxxxxxxxxx", false, 404, "does not exist", 0},
		{"https://www.youtube.com/channel/UC_x5XG1OV2P6uZZ5FSM9Ttw", true, 200, "", 0},
		{"mailto:info@example.gr", true, 0, "", 0},
		{"mailto:a@example.gr,b@example.com?subject=Hi", true, 0, "", 0},
		{"mailto:not-an-email", false, 0, "invalid email", 0},
		{"mailto:?subject=x", false, 0, "without address", 0},
		{"tel:+302101234567", true, 0, "", 0},
		{"", false, 0, "empty", 0},
		{"not a url", false, 0, "invalid url", 0},
		{"ftp://files.example.com/a", false, 0, "unsupported scheme", 0},
		{"javascript:alert(1)", false, 0, "invalid url", 0},
		{"http://", false, 0, "missing host", 0},
		{"https://localhostonly/x", false, 0, "bad host", 0},
	}
	var urls []string
	for _, tc := range tests {
		urls = append(urls, tc.url)
	}
	urls = append(urls, "https://site.test/ok") // duplicate
	res := l.Check(context.Background(), urls)
	if len(res) != len(tests) {
		t.Errorf("got %d results for %d unique urls", len(res), len(tests))
	}
	for _, tc := range tests {
		h, ok := res[tc.url]
		if !ok {
			t.Errorf("%q: missing result", tc.url)
			continue
		}
		if h.URL != tc.url || h.OK != tc.ok || h.Status != tc.status || !strings.Contains(strings.ToLower(h.Error), strings.ToLower(tc.errSub)) {
			t.Errorf("%q: ok=%v status=%d err=%q, want ok=%v status=%d err~%q", tc.url, h.OK, h.Status, h.Error, tc.ok, tc.status, tc.errSub)
		}
		if tc.errSub == "" && h.Error != "" {
			t.Errorf("%q: unexpected error %q", tc.url, h.Error)
		}
		if h.Redirects != tc.redirects && tc.status != 0 {
			t.Errorf("%q: redirects %d, want %d", tc.url, h.Redirects, tc.redirects)
		}
		if h.CheckedAt.IsZero() {
			t.Errorf("%q: CheckedAt not set", tc.url)
		}
	}
	if got := res["https://site.test/redir/3"].FinalURL; !strings.HasSuffix(got, "/redir/0") {
		t.Errorf("final url %q", got)
	}
	// HEAD first: a plain site is checked with one HEAD; social sites skip HEAD.
	if fw.count("HEAD site.test/ok") == 0 || fw.count("GET site.test/ok") != 0 {
		t.Errorf("site.test/ok: HEAD %d GET %d", fw.count("HEAD site.test/ok"), fw.count("GET site.test/ok"))
	}
	if fw.count("HEAD site.test/head405") != 1 || fw.count("GET site.test/head405") != 1 {
		t.Error("HEAD 405 must fall back to GET")
	}
	if fw.count("HEAD instagram.com/ghost/") != 0 {
		t.Error("social profiles must be fetched with GET directly")
	}
	// Cache: a second run does not touch the network.
	before := fw.count("HEAD site.test/missing") + fw.count("GET site.test/missing")
	res2 := l.Check(context.Background(), []string{"https://site.test/missing", "https://site.test/ok"})
	if after := fw.count("HEAD site.test/missing") + fw.count("GET site.test/missing"); after != before {
		t.Errorf("cached check hit the server %d times", after-before)
	}
	if res2["https://site.test/missing"].Status != 404 {
		t.Errorf("cached result %+v", res2["https://site.test/missing"])
	}
	l.ClearCache()
	l.Check(context.Background(), []string{"https://site.test/missing"})
	if after := fw.count("HEAD site.test/missing") + fw.count("GET site.test/missing"); after == before {
		t.Error("ClearCache did not clear")
	}
}

func TestLinkCheckerCancel(t *testing.T) {
	l, _ := newTestChecker(t)
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	urls := []string{"https://site.test/slow"}
	for i := 0; i < 20; i++ {
		urls = append(urls, fmt.Sprintf("https://site.test/slow?i=%d", i))
	}
	start := time.Now()
	res := l.Check(ctx, urls)
	if el := time.Since(start); el > 2*time.Second {
		t.Errorf("check took %v after cancel", el)
	}
	for _, u := range urls {
		h := res[u]
		if h.OK || h.Error == "" {
			t.Errorf("%s: %+v, want an error", u, h)
		}
	}
	// Results of a canceled run are not cached.
	if _, ok := l.cached(urls[0]); ok {
		t.Error("canceled result was cached")
	}
}

func TestNormalizeURL(t *testing.T) {
	tests := []struct {
		in, want string
		err      bool
	}{
		{"https://example.com/a#frag", "https://example.com/a", false},
		{"example.gr/path?q=1", "https://example.gr/path?q=1", false},
		{"//cdn.example.com/x", "https://cdn.example.com/x", false},
		{"HTTP://Example.com", "http://Example.com", false},
		{"http://127.0.0.1:8080/", "http://127.0.0.1:8080/", false},
		{"http://localhost/", "http://localhost/", false},
		{"word", "", true},
		{"https://exa mple.com", "", true},
		{"mailto:x@y.z", "", true},
	}
	for _, tc := range tests {
		u, err := normalizeURL(tc.in)
		if (err != nil) != tc.err {
			t.Errorf("normalizeURL(%q) err = %v, want err %v", tc.in, err, tc.err)
			continue
		}
		if err == nil && u.String() != tc.want {
			t.Errorf("normalizeURL(%q) = %q, want %q", tc.in, u.String(), tc.want)
		}
	}
}

func TestPlatformOf(t *testing.T) {
	tests := map[string]string{
		"www.instagram.com": model.PlatInstagram,
		"instagram.com":     model.PlatInstagram,
		"m.facebook.com":    model.PlatFacebook,
		"fb.me":             model.PlatFacebook,
		"twitter.com":       model.PlatX,
		"x.com":             model.PlatX,
		"vm.tiktok.com":     model.PlatTikTok,
		"youtu.be":          model.PlatYouTube,
		"notinstagram.com":  model.PlatWebsite,
		"example.gr":        model.PlatWebsite,
	}
	for host, want := range tests {
		if got := platformOf(host).name; got != want {
			t.Errorf("platformOf(%q) = %q, want %q", host, got, want)
		}
	}
}

func TestLinkCheckerZeroValue(t *testing.T) {
	var l LinkChecker // must not panic
	res := l.Check(context.Background(), []string{"mailto:a@b.gr", "bad url"})
	if !res["mailto:a@b.gr"].OK || res["bad url"].OK {
		t.Errorf("zero value results %+v", res)
	}
}
