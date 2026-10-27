package analysis

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/mail"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"kleos/internal/model"
)

// Link checking defaults.
const (
	linkConcurrency  = 8
	linkTimeout      = 8 * time.Second
	linkHeadTimeout  = 4 * time.Second // HEAD gets half the budget, GET the rest
	linkMaxRedirects = 10
	linkCacheTTL     = 6 * time.Hour
	linkErrCacheTTL  = 15 * time.Minute // network errors are retried sooner
	socialBodyLimit  = 256 << 10
	tiktokBodyLimit  = 1 << 20 // TikTok puts its user JSON at ~500 KB
	browserUA        = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/141.0.0.0 Safari/537.36"
)

// Error texts used in LinkHealth.Error for links that work but cannot be
// verified (OK stays true).
const (
	LinkUnverifiable = "unverifiable (bot-protected)"
	LinkLoginWall    = "unverifiable (login wall)"
	LinkRateLimited  = "unverifiable (rate-limited)"
)

var errTooManyRedirects = errors.New("too many redirects")

// LinkChecker checks URLs with bounded concurrency and caching.
type LinkChecker struct {
	http  *http.Client
	ytAPI string // YouTube host for oEmbed / RSS checks (tests override it)

	mu    sync.Mutex
	cache map[string]linkCacheEntry
	once  sync.Once // fills a zero-value LinkChecker with defaults
}

type linkCacheEntry struct {
	h       model.LinkHealth
	expires time.Time
}

// NewLinkChecker creates a checker. The client is copied: redirects are
// limited to 10, the cookie jar is removed (cookies are never sent) and the
// per-URL timeout is enforced through the request context. A nil client
// uses a dedicated transport.
func NewLinkChecker(httpClient *http.Client) *LinkChecker {
	var c http.Client
	if httpClient != nil {
		c = *httpClient
	} else {
		tr := http.DefaultTransport.(*http.Transport).Clone()
		tr.MaxIdleConnsPerHost = 4
		tr.ResponseHeaderTimeout = linkTimeout
		c.Transport = tr
	}
	c.Jar = nil
	c.Timeout = 0
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) > linkMaxRedirects {
			return errTooManyRedirects
		}
		req.Header.Del("Cookie")
		return nil
	}
	return &LinkChecker{http: &c, ytAPI: "https://www.youtube.com", cache: map[string]linkCacheEntry{}}
}

// Check returns the health of each URL (keyed by the input URL).
func (l *LinkChecker) Check(ctx context.Context, urls []string) map[string]model.LinkHealth {
	l.ensure()
	out := make(map[string]model.LinkHealth, len(urls))
	var todo []string
	seen := map[string]bool{}
	for _, u := range urls {
		if seen[u] {
			continue
		}
		seen[u] = true
		if h, ok := l.cached(u); ok {
			out[u] = h
			continue
		}
		todo = append(todo, u)
	}
	if len(todo) == 0 {
		return out
	}
	jobs := make(chan string)
	var (
		mu sync.Mutex
		wg sync.WaitGroup
	)
	for w := 0; w < min(linkConcurrency, len(todo)); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for u := range jobs {
				h := l.CheckOne(ctx, u)
				mu.Lock()
				out[u] = h
				mu.Unlock()
			}
		}()
	}
feed:
	for _, u := range todo {
		select {
		case jobs <- u:
		case <-ctx.Done():
			break feed
		}
	}
	close(jobs)
	wg.Wait()
	for _, u := range todo { // canceled before being checked
		if _, ok := out[u]; !ok {
			out[u] = model.LinkHealth{URL: u, Error: ctx.Err().Error(), CheckedAt: time.Now().UTC()}
		}
	}
	return out
}

// CheckOne checks one URL (using the cache).
func (l *LinkChecker) CheckOne(ctx context.Context, raw string) model.LinkHealth {
	l.ensure()
	if h, ok := l.cached(raw); ok {
		return h
	}
	h := l.check(ctx, raw)
	if ctx.Err() == nil { // never cache results of a canceled run
		ttl := linkCacheTTL
		if h.Status == 0 && !h.OK {
			ttl = linkErrCacheTTL
		}
		l.mu.Lock()
		l.cache[raw] = linkCacheEntry{h: h, expires: time.Now().Add(ttl)}
		l.mu.Unlock()
	}
	return h
}

// ensure makes a zero-value LinkChecker usable (NewLinkChecker is preferred).
func (l *LinkChecker) ensure() {
	l.once.Do(func() {
		if l.http == nil {
			l.http = NewLinkChecker(nil).http
		}
		if l.ytAPI == "" {
			l.ytAPI = "https://www.youtube.com"
		}
		l.mu.Lock()
		if l.cache == nil {
			l.cache = map[string]linkCacheEntry{}
		}
		l.mu.Unlock()
	})
}

// ClearCache forgets every cached result.
func (l *LinkChecker) ClearCache() {
	l.mu.Lock()
	l.cache = map[string]linkCacheEntry{}
	l.mu.Unlock()
}

func (l *LinkChecker) cached(raw string) (model.LinkHealth, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	e, ok := l.cache[raw]
	if !ok {
		return model.LinkHealth{}, false
	}
	if time.Now().After(e.expires) {
		delete(l.cache, raw)
		return model.LinkHealth{}, false
	}
	return e.h, true
}

// check performs the network check of one URL.
func (l *LinkChecker) check(ctx context.Context, raw string) (h model.LinkHealth) {
	h = model.LinkHealth{URL: raw, CheckedAt: time.Now().UTC()}
	s := strings.TrimSpace(raw)
	lower := strings.ToLower(s)
	switch {
	case s == "":
		h.Error = "empty url"
		return h
	case strings.HasPrefix(lower, "mailto:"):
		return checkMailto(h, s)
	case strings.HasPrefix(lower, "tel:"):
		h.OK, h.FinalURL = true, s
		return h
	}
	u, err := normalizeURL(s)
	if err != nil {
		h.Error = err.Error()
		return h
	}
	start := time.Now()
	ctx, cancel := context.WithTimeout(ctx, linkTimeout)
	defer cancel()
	defer func() { h.ResponseMs = int(time.Since(start).Milliseconds()) }()

	plat := platformOf(u.Hostname())
	var resp *http.Response
	if !plat.inspect { // HEAD first; many servers reject it, so fall back to GET
		hctx, hcancel := context.WithTimeout(ctx, linkHeadTimeout)
		resp, err = l.do(hctx, http.MethodHead, u.String())
		if err == nil && resp.StatusCode < 400 {
			resp.Body.Close()
			hcancel()
			fillStatus(&h, resp, plat)
			return l.afterOK(ctx, h, u, plat)
		}
		if resp != nil {
			resp.Body.Close()
		}
		hcancel()
		if ctx.Err() != nil {
			h.Error = describeNetErr(ctx.Err())
			return h
		}
	}
	resp, err = l.do(ctx, http.MethodGet, u.String())
	if err != nil {
		h.Error = describeNetErr(err)
		if errors.Is(err, errTooManyRedirects) {
			h.Redirects = linkMaxRedirects
		}
		return h
	}
	defer resp.Body.Close()
	fillStatus(&h, resp, plat)
	if h.OK && h.Error == "" && plat.inspect && resp.StatusCode == http.StatusOK {
		limit := socialBodyLimit
		if plat.name == model.PlatTikTok {
			limit = tiktokBodyLimit
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, int64(limit)))
		inspectBody(&h, plat, resp.Request.URL, body)
	} else {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 32<<10))
	}
	if h.OK && h.Error == "" {
		return l.afterOK(ctx, h, u, plat)
	}
	return h
}

func (l *LinkChecker) do(ctx context.Context, method, target string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", browserUA)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "el,en;q=0.8")
	return l.http.Do(req)
}

// fillStatus maps the HTTP response to Status / OK / FinalURL / Redirects.
func fillStatus(h *model.LinkHealth, resp *http.Response, plat platform) {
	code := resp.StatusCode
	h.Status = code
	h.FinalURL = resp.Request.URL.String()
	h.Redirects = 0
	for r := resp.Request; r != nil && r.Response != nil; r = r.Response.Request {
		h.Redirects++
	}
	switch {
	case code >= 200 && code < 400:
		h.OK = true
	case plat.social && (code == 403 || code == 429 || code == 999 || (plat.name == model.PlatFacebook && code == 400)):
		h.OK, h.Error = true, LinkUnverifiable
	// Social sites behind bot protection also answer 5xx / Cloudflare 52x to
	// automated checks (X/Twitter returns 520); only 404/410 prove a dead link.
	case plat.social && code >= 500:
		h.OK, h.Error = true, LinkUnverifiable
	case code == 999: // LinkedIn's bot answer
		h.OK, h.Error = true, LinkUnverifiable
	case (code == 403 || code == 503) && (resp.Header.Get("Cf-Mitigated") == "challenge" ||
		strings.Contains(strings.ToLower(resp.Header.Get("Server")), "cloudflare")):
		h.OK, h.Error = true, LinkUnverifiable
	case code == 429:
		h.OK, h.Error = true, LinkRateLimited
	default:
		h.OK = false
		h.Error = "HTTP " + strconv.Itoa(code)
		if t := http.StatusText(code); t != "" {
			h.Error += " " + t
		}
	}
}

// afterOK runs the cheap YouTube existence checks (oEmbed for videos, RSS
// for channel ids) because YouTube answers 200 for removed videos and
// unknown channel ids and puts its error text ~800 KB into the page.
func (l *LinkChecker) afterOK(ctx context.Context, h model.LinkHealth, u *url.URL, plat platform) model.LinkHealth {
	if plat.name != model.PlatYouTube {
		return h
	}
	final := u
	if f, err := url.Parse(h.FinalURL); err == nil && f.Host != "" {
		final = f
	}
	var probe string
	if id := youtubeVideoID(final); id != "" {
		probe = l.ytAPI + "/oembed?format=json&url=" + url.QueryEscape("https://www.youtube.com/watch?v="+id)
	} else if ch := youtubeChannelID(final); ch != "" {
		probe = l.ytAPI + "/feeds/videos.xml?channel_id=" + url.QueryEscape(ch)
	} else {
		return h
	}
	resp, err := l.do(ctx, http.MethodGet, probe)
	if err != nil {
		return h // the page itself answered; keep its verdict
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	switch resp.StatusCode {
	case http.StatusNotFound, http.StatusBadRequest, http.StatusGone:
		h.OK, h.Status = false, http.StatusNotFound
		h.Error = "not found (YouTube video or channel does not exist)"
	case http.StatusUnauthorized, http.StatusForbidden:
		h.Error = "unverifiable (private or embedding disabled)"
	}
	return h
}

var (
	ytVideoPathRe = regexp.MustCompile(`^/(?:shorts|live|embed|v)/([A-Za-z0-9_-]{11})`)
	ytChannelRe   = regexp.MustCompile(`^/channel/(UC[A-Za-z0-9_-]{22})`)
)

func youtubeVideoID(u *url.URL) string {
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	if host == "youtu.be" {
		id := strings.Trim(u.Path, "/")
		if ValidVideoID(id) {
			return id
		}
		return ""
	}
	if u.Path == "/watch" {
		if id := u.Query().Get("v"); ValidVideoID(id) {
			return id
		}
	}
	if m := ytVideoPathRe.FindStringSubmatch(u.Path); m != nil {
		return m[1]
	}
	return ""
}

func youtubeChannelID(u *url.URL) string {
	if m := ytChannelRe.FindStringSubmatch(u.Path); m != nil {
		return m[1]
	}
	return ""
}

// platform describes how a host is checked.
type platform struct {
	name    string
	social  bool // bot-protected: 403/429/999 mean "unverifiable"
	inspect bool // GET directly and look at the body of a 200
}

func platformOf(host string) platform {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	is := func(domains ...string) bool {
		for _, d := range domains {
			if host == d || strings.HasSuffix(host, "."+d) {
				return true
			}
		}
		return false
	}
	switch {
	case is("instagram.com", "instagr.am"):
		return platform{model.PlatInstagram, true, true}
	case is("tiktok.com"):
		return platform{model.PlatTikTok, true, true}
	case is("facebook.com", "fb.com", "fb.me", "fb.watch"):
		return platform{model.PlatFacebook, true, true}
	case is("x.com", "twitter.com"):
		return platform{model.PlatX, true, false}
	case is("threads.net", "threads.com"):
		return platform{model.PlatThreads, true, true}
	case is("linkedin.com", "lnkd.in"):
		return platform{model.PlatLinkedIn, true, false}
	case is("youtube.com", "youtu.be"):
		return platform{model.PlatYouTube, false, false}
	}
	return platform{name: model.PlatWebsite}
}

var (
	tiktokDetailRe = regexp.MustCompile(`"webapp\.(?:user|video)-detail":\{"statusCode":(\d+)`)
	titleRe        = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	apostrophes    = strings.NewReplacer("&#x27;", "'", "&#39;", "'", "\\u0027", "'", "’", "'", "&apos;", "'")
)

// notFoundPhrases appear on the "missing profile" pages of the platforms
// (checked in the <title> and in the visible body prefix).
var notFoundPhrases = map[string][]string{
	model.PlatInstagram: {"page not found", "sorry, this page isn't available"},
	model.PlatFacebook:  {"this content isn't available", "this page isn't available", "the link you followed may be broken"},
	model.PlatThreads:   {"sorry, this page isn't available", "page not found"},
	model.PlatTikTok:    {},
}

// inspectBody looks at the first bytes of a 200 page of a social site and
// flags "not found" pages (OK=false, Status 404) and login/bot walls.
func inspectBody(h *model.LinkHealth, plat platform, final *url.URL, body []byte) {
	p := strings.ToLower(final.Path)
	if strings.Contains(p, "/accounts/login") || strings.HasPrefix(p, "/login") || strings.Contains(p, "/checkpoint") {
		h.Error = LinkLoginWall
		return
	}
	if plat.name == model.PlatTikTok {
		if m := tiktokDetailRe.FindSubmatch(body); m != nil {
			switch string(m[1]) {
			case "0":
			case "10202", "10221", "10204":
				notFound(h, "TikTok account or video not found")
			default:
				h.Error = LinkUnverifiable
			}
		}
		return
	}
	title := ""
	if m := titleRe.FindSubmatch(body); m != nil {
		title = strings.ToLower(apostrophes.Replace(string(bytes.TrimSpace(m[1]))))
	}
	for _, phrase := range notFoundPhrases[plat.name] {
		if strings.Contains(title, phrase) {
			notFound(h, "page says \""+phrase+"\"")
			return
		}
	}
	// Visible error text outside the title (only phrases that are not
	// shipped as UI strings on valid pages).
	low := strings.ToLower(apostrophes.Replace(string(body)))
	for _, phrase := range notFoundPhrases[plat.name] {
		if strings.HasPrefix(phrase, "sorry,") || strings.HasPrefix(phrase, "the link you followed") {
			if strings.Contains(low, phrase) {
				notFound(h, "page says \""+phrase+"\"")
				return
			}
		}
	}
	// Instagram serves its generic error shell to bots for valid and missing
	// profiles alike: we cannot tell them apart.
	if plat.name == model.PlatInstagram && strings.Contains(low, `"pageid":"httperrorpage"`) {
		h.Error = LinkUnverifiable
	}
}

func notFound(h *model.LinkHealth, why string) {
	h.OK = false
	h.Status = http.StatusNotFound
	h.Error = "not found (" + why + ")"
}

func checkMailto(h model.LinkHealth, s string) model.LinkHealth {
	addr := s[len("mailto:"):]
	if i := strings.IndexByte(addr, '?'); i >= 0 {
		addr = addr[:i]
	}
	if dec, err := url.PathUnescape(addr); err == nil {
		addr = dec
	}
	h.FinalURL = s
	if strings.TrimSpace(addr) == "" {
		h.Error = "mailto without address"
		return h
	}
	for _, a := range strings.Split(addr, ",") {
		if _, err := mail.ParseAddress(strings.TrimSpace(a)); err != nil {
			h.Error = "invalid email address " + strconv.Quote(strings.TrimSpace(a))
			return h
		}
	}
	h.OK = true
	return h
}

var bareDomainRe = regexp.MustCompile(`(?i)^[a-z0-9](?:[a-z0-9-]*[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]*[a-z0-9])?)*\.[a-z]{2,}(?:[:/?#]|$)`)

// normalizeURL validates a link and adds https:// to bare domains
// ("instagram.com/x").
func normalizeURL(s string) (*url.URL, error) {
	if strings.ContainsAny(s, " \t\r\n") {
		return nil, fmt.Errorf("invalid url: contains whitespace")
	}
	if strings.HasPrefix(s, "//") {
		s = "https:" + s
	} else if !strings.Contains(s, "://") {
		if !bareDomainRe.MatchString(s) {
			return nil, fmt.Errorf("invalid url: missing scheme")
		}
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return nil, fmt.Errorf("invalid url: %w", err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, fmt.Errorf("invalid url: unsupported scheme %q", u.Scheme)
	}
	host := u.Hostname()
	if host == "" {
		return nil, fmt.Errorf("invalid url: missing host")
	}
	if net.ParseIP(host) == nil && host != "localhost" && !strings.Contains(host, ".") {
		return nil, fmt.Errorf("invalid url: bad host %q", host)
	}
	u.Fragment = ""
	return u, nil
}

// describeNetErr turns transport errors into short messages.
func describeNetErr(err error) string {
	var dnsErr *net.DNSError
	switch {
	case errors.Is(err, errTooManyRedirects):
		return fmt.Sprintf("too many redirects (> %d)", linkMaxRedirects)
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.As(err, &dnsErr):
		if dnsErr.IsNotFound {
			return "host not found"
		}
		return "dns error: " + dnsErr.Err
	}
	var uerr *url.Error
	if errors.As(err, &uerr) {
		if uerr.Timeout() {
			return "timeout"
		}
		return uerr.Err.Error()
	}
	return err.Error()
}
