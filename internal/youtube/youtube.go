// Package youtube reads channels and videos from YouTube with the Data API v3
// (API key) or without a key (InnerTube JSON API, channel About panel, RSS,
// watch pages), and publishes metadata changes with OAuth (publish.go).
//
// Modes:
//   - "api": Data API v3 with Config.APIKey. Quota units are tracked per
//     method (see Usage). Official About links are not exposed by the Data
//     API, so they are always scraped keyless.
//   - "keyless": no key. InnerTube browse/player/next/search/resolve_url with
//     a WEB client context (hl=en for stable number parsing, gl=Config.Region),
//     EU consent cookies, RSS and watch-page fallbacks, optional yt-dlp.
//   - "auto" (default): api when a key is configured; falls back to keyless
//     when the quota is exhausted or the key is rejected.
package youtube

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"kleos/internal/model"
)

// ErrNotFound is returned when a channel or video does not exist.
var ErrNotFound = errors.New("youtube: not found")

// Config configures the client.
type Config struct {
	APIKey    string       // YouTube Data API v3 key (optional)
	Mode      string       // auto | api | keyless  (auto = api when a key exists)
	Region    string       // regionCode, default "GR"
	Lang      string       // hl / relevanceLanguage, default "el"
	HTTP      *http.Client // optional
	YtDlpPath string       // optional fallback for tags / metadata
}

// Client talks to YouTube. Safe for concurrent use.
type Client struct {
	cfg Config

	once         sync.Once
	hc           *http.Client
	hcNoRedirect *http.Client
	cache        *ttlCache
	sem          chan struct{} // keyless in-flight request limit
	clientVer    atomic.Value  // InnerTube WEB client version (string)

	mu           sync.Mutex
	usage        usageState
	suspendUntil time.Time // auto mode: API suspended until (quota / key problem)
	suspendWhy   string
}

// Tunables.
const (
	defaultMaxVideos   = 30
	videoConcurrency   = 6  // per-video fetches
	keylessInFlight    = 10 // all keyless requests of one client
	cacheTTL           = 10 * time.Minute
	shortsCacheTTL     = 24 * time.Hour
	defaultHTTPTimeout = 30 * time.Second
)

// New creates a client.
func New(cfg Config) *Client {
	c := &Client{cfg: cfg}
	c.init()
	return c
}

func (c *Client) init() {
	c.once.Do(func() {
		if c.cfg.Region == "" {
			c.cfg.Region = "GR"
		}
		c.cfg.Region = strings.ToUpper(c.cfg.Region)
		if c.cfg.Lang == "" {
			c.cfg.Lang = "el"
		}
		c.cfg.Mode = strings.ToLower(strings.TrimSpace(c.cfg.Mode))
		if c.cfg.Mode == "" {
			c.cfg.Mode = "auto"
		}
		c.cfg.APIKey = strings.TrimSpace(c.cfg.APIKey)
		if c.cfg.HTTP != nil {
			c.hc = c.cfg.HTTP
		} else {
			tr := http.DefaultTransport.(*http.Transport).Clone()
			tr.MaxIdleConns = 64
			tr.MaxIdleConnsPerHost = 16
			tr.DialContext = (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext
			tr.TLSHandshakeTimeout = 10 * time.Second
			tr.ResponseHeaderTimeout = 20 * time.Second
			c.hc = &http.Client{Timeout: defaultHTTPTimeout, Transport: tr}
		}
		nr := *c.hc
		nr.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		c.hcNoRedirect = &nr
		c.cache = newTTLCache(4000)
		c.sem = make(chan struct{}, keylessInFlight)
		c.clientVer.Store(defaultClientVersion)
		c.usage.byMethod = map[string]int{}
	})
}

// Mode is the effective data mode: "api" or "keyless".
func (c *Client) Mode() string {
	c.init()
	if c.useAPI() {
		return "api"
	}
	return "keyless"
}

func (c *Client) useAPI() bool {
	if c.cfg.APIKey == "" {
		return false
	}
	switch c.cfg.Mode {
	case "keyless":
		return false
	case "api":
		return true
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return time.Now().After(c.suspendUntil)
}

// fallbackable reports whether an API error should switch auto mode to keyless.
func fallbackable(err error) bool {
	return errors.Is(err, ErrQuotaExceeded) || errors.Is(err, ErrKeyInvalid) || errors.Is(err, ErrAccessNotConfigured)
}

// withFallback runs apiFn in api mode and klFn in keyless mode. In auto mode
// an exhausted quota / rejected key suspends the API and reruns klFn.
func (c *Client) withFallback(apiFn, klFn func() error) error {
	if !c.useAPI() {
		return klFn()
	}
	err := apiFn()
	if err == nil || c.cfg.Mode != "auto" || !fallbackable(err) {
		return err
	}
	c.suspendAPI(err)
	return klFn()
}

func (c *Client) suspendAPI(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if errors.Is(err, ErrQuotaExceeded) {
		c.suspendUntil = nextPacificMidnight(time.Now())
	} else {
		c.suspendUntil = time.Now().Add(time.Hour)
	}
	c.suspendWhy = err.Error()
	c.usage.lastErr = err.Error()
}

// ListOptions controls ListVideos.
type ListOptions struct {
	Max           int  // newest N uploads (default 30)
	IncludeShorts bool // include Shorts
	// ShortsOnly lists only Shorts (IncludeShorts is implied).
	ShortsOnly  bool
	IncludeLive bool // include live streams / premieres
	Progress    func(done, total int)
	// SkipComments skips the keyless comment-count lookup (one extra request
	// per video); Comments stays 0. The Data API always returns comments.
	SkipComments bool
	// ListOnly returns what the channel list gives, without a request per video:
	// no description and no tags. Use VideoDescription for the videos you need.
	// The Data API ignores this: it always returns everything.
	ListOnly bool
}

// ChannelHit is a channel found by search or trending.
type ChannelHit struct {
	ChannelID   string `json:"channelId"`
	Title       string `json:"title"`
	Handle      string `json:"handle"`
	AvatarURL   string `json:"avatarUrl"`
	Description string `json:"description"`
	Subscribers int64  `json:"subscribers"`
	VideoCount  int64  `json:"videoCount"`
	Source      string `json:"source"` // search | trending
	Query       string `json:"query"`
	// Country is the channel country (ISO code) when known (trending hits,
	// api-mode hits with a country set).
	Country string `json:"country,omitempty"`
	// Hits counts how many trending videos / sources pointed to the channel.
	Hits int `json:"hits,omitempty"`
}

// Usage reports quota use.
type Usage struct {
	Mode       string `json:"mode"`
	UnitsToday int    `json:"unitsToday"` // Data API quota units (10,000/day free)
	Requests   int    `json:"requests"`   // Data API requests today
	// ByMethod is the quota units spent today per Data API method ("videos.list" ...).
	ByMethod map[string]int `json:"byMethod,omitempty"`
	// KeylessRequests counts InnerTube / page / feed requests since start.
	KeylessRequests int `json:"keylessRequests"`
	// Day is the Pacific-time date the quota counters belong to (quota resets at PT midnight).
	Day string `json:"day"`
	// QuotaLimit is the default daily quota (10,000 units).
	QuotaLimit int `json:"quotaLimit"`
	// Fallback is true when auto mode switched to keyless; FallbackReason says why.
	Fallback       bool   `json:"fallback"`
	FallbackReason string `json:"fallbackReason,omitempty"`
	FallbackUntil  string `json:"fallbackUntil,omitempty"`
	LastError      string `json:"lastError,omitempty"`
}

// ResolveChannel turns any input (channel URL, @handle, handle URL, UC id,
// /c/ or /user/ URL, video URL or id) into a channel id (UC...).
func (c *Client) ResolveChannel(ctx context.Context, input string) (string, error) {
	c.init()
	ref := parseChannelRef(input)
	switch ref.kind {
	case refInvalid:
		return "", fmt.Errorf("%w: %q is not a channel URL, @handle, channel id or video link", ErrInvalidInput, input)
	case refID:
		return ref.value, nil
	}
	key := fmt.Sprintf("resolve:%d:%s", ref.kind, strings.ToLower(ref.value))
	return cached(c.cache, key, cacheTTL, func() (string, error) {
		var id string
		err := c.withFallback(
			func() (err error) { id, err = c.apiResolve(ctx, ref); return },
			func() (err error) { id, err = c.klResolve(ctx, ref); return },
		)
		return id, err
	})
}

// channelIDFor accepts a channel id or any resolvable input.
func (c *Client) channelIDFor(ctx context.Context, input string) (string, error) {
	input = strings.TrimSpace(input)
	if IsChannelID(input) {
		return input, nil
	}
	return c.ResolveChannel(ctx, input)
}

// GetChannel returns channel metadata: title, handle, description, country,
// avatar, banner, statistics, keywords, official About links and public e-mails.
// Any input accepted by ResolveChannel works too.
func (c *Client) GetChannel(ctx context.Context, channelID string) (*model.Creator, error) {
	c.init()
	id, err := c.channelIDFor(ctx, channelID)
	if err != nil {
		return nil, err
	}
	var cr *model.Creator
	err = c.withFallback(
		func() (err error) { cr, err = c.apiChannel(ctx, id); return },
		func() (err error) { cr, err = c.klChannel(ctx, id); return },
	)
	return cr, err
}

// ListVideos returns the newest uploads with FULL description and tags
// (TagsKnown=false only when tags could not be read), newest first.
func (c *Client) ListVideos(ctx context.Context, channelID string, opts ListOptions) ([]model.Video, error) {
	c.init()
	id, err := c.channelIDFor(ctx, channelID)
	if err != nil {
		return nil, err
	}
	if opts.Max <= 0 {
		opts.Max = defaultMaxVideos
	}
	opts.Max = min(opts.Max, 1000)
	var vids []model.Video
	err = c.withFallback(
		func() (err error) { vids, err = c.apiListVideos(ctx, id, opts); return },
		func() (err error) { vids, err = c.klListVideos(ctx, id, opts); return },
	)
	return vids, err
}

// GetVideo returns one video with full metadata. A URL is accepted too.
func (c *Client) GetVideo(ctx context.Context, videoID string) (*model.Video, error) {
	c.init()
	id := ParseVideoID(videoID)
	if id == "" {
		return nil, fmt.Errorf("%w: %q is not a video id or URL", ErrInvalidInput, videoID)
	}
	var v *model.Video
	err := c.withFallback(
		func() (err error) { v, err = c.apiGetVideo(ctx, id); return },
		func() (err error) { v, err = c.klGetVideo(ctx, id, true); return },
	)
	return v, err
}

// VideoDescription returns the full description of one video. Without an API key
// it uses /next: it is fast, and a bot check on /player does not stop it.
func (c *Client) VideoDescription(ctx context.Context, videoID string) (string, error) {
	c.init()
	var out string
	err := c.withFallback(
		func() error {
			v, err := c.apiGetVideo(ctx, videoID)
			if err == nil {
				out = v.Description
			}
			return err
		},
		func() error {
			info, err := c.klNextInfo(ctx, videoID)
			if err == nil {
				out = info.Description
			}
			return err
		},
	)
	return out, err
}

// SearchChannels searches channels (region GR, language el by default).
func (c *Client) SearchChannels(ctx context.Context, query string, max int) ([]ChannelHit, error) {
	c.init()
	query = strings.TrimSpace(query)
	if query == "" {
		return []ChannelHit{}, nil
	}
	if max <= 0 {
		max = 20
	}
	max = min(max, 200)
	var hits []ChannelHit
	err := c.withFallback(
		func() (err error) { hits, err = c.apiSearchChannels(ctx, query, max); return },
		func() (err error) { hits, err = c.klSearchChannels(ctx, query, max); return },
	)
	if hits == nil && err == nil {
		hits = []ChannelHit{}
	}
	return hits, err
}

// TrendingChannels returns channels behind the current trending videos of the region.
//
// api mode: videos.list chart=mostPopular for several categories. keyless:
// the classic Trending page was retired in 2025 and YouTube Charts does not
// cover Greece, so the regional topic destinations (News, Sports, Gaming) and
// "most viewed this week" searches are combined; Greek-language channels win.
func (c *Client) TrendingChannels(ctx context.Context, max int) ([]ChannelHit, error) {
	c.init()
	if max <= 0 {
		max = 50
	}
	max = min(max, 300)
	var hits []ChannelHit
	err := c.withFallback(
		func() (err error) { hits, err = c.apiTrendingChannels(ctx, max); return },
		func() (err error) { hits, err = c.klTrendingChannels(ctx, max); return },
	)
	if hits == nil && err == nil {
		hits = []ChannelHit{}
	}
	return hits, err
}

// Usage returns quota usage counters.
func (c *Client) Usage() Usage {
	c.init()
	mode := c.Mode()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.rollDayLocked()
	u := Usage{
		Mode:            mode,
		UnitsToday:      c.usage.units,
		Requests:        c.usage.requests,
		ByMethod:        make(map[string]int, len(c.usage.byMethod)),
		KeylessRequests: c.usage.keyless,
		Day:             c.usage.day,
		QuotaLimit:      10000,
		LastError:       c.usage.lastErr,
	}
	for k, v := range c.usage.byMethod {
		u.ByMethod[k] = v
	}
	if c.cfg.APIKey != "" && c.cfg.Mode == "auto" && time.Now().Before(c.suspendUntil) {
		u.Fallback = true
		u.FallbackReason = c.suspendWhy
		u.FallbackUntil = c.suspendUntil.UTC().Format(time.RFC3339)
	}
	return u
}

// ---------------------------------------------------------------------------
// usage accounting
// ---------------------------------------------------------------------------

type usageState struct {
	day      string
	units    int
	requests int
	byMethod map[string]int
	keyless  int
	lastErr  string
}

func (c *Client) rollDayLocked() {
	day := pacificNow(time.Now()).Format("2006-01-02")
	if c.usage.day != day {
		c.usage.day = day
		c.usage.units = 0
		c.usage.requests = 0
		c.usage.byMethod = map[string]int{}
	}
}

func (c *Client) countAPI(method string, units int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.rollDayLocked()
	c.usage.units += units
	c.usage.requests++
	c.usage.byMethod[method] += units
}

func (c *Client) countKeyless() {
	c.mu.Lock()
	c.usage.keyless++
	c.mu.Unlock()
}

func (c *Client) noteError(err error) {
	if err == nil {
		return
	}
	c.mu.Lock()
	c.usage.lastErr = err.Error()
	c.mu.Unlock()
}

var pacific = func() *time.Location {
	if loc, err := time.LoadLocation("America/Los_Angeles"); err == nil {
		return loc
	}
	return nil
}()

// pacificNow converts t to US Pacific time (DST rules applied manually when
// the tz database is unavailable).
func pacificNow(t time.Time) time.Time {
	if pacific != nil {
		return t.In(pacific)
	}
	u := t.UTC()
	y := u.Year()
	// DST: second Sunday of March 10:00 UTC .. first Sunday of November 09:00 UTC
	start := nthSunday(y, time.March, 2).Add(10 * time.Hour)
	end := nthSunday(y, time.November, 1).Add(9 * time.Hour)
	if !u.Before(start) && u.Before(end) {
		return u.In(time.FixedZone("PDT", -7*3600))
	}
	return u.In(time.FixedZone("PST", -8*3600))
}

func nthSunday(year int, month time.Month, n int) time.Time {
	d := time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)
	for d.Weekday() != time.Sunday {
		d = d.AddDate(0, 0, 1)
	}
	return d.AddDate(0, 0, 7*(n-1))
}

func nextPacificMidnight(now time.Time) time.Time {
	p := pacificNow(now)
	mid := time.Date(p.Year(), p.Month(), p.Day(), 0, 0, 0, 0, p.Location()).AddDate(0, 0, 1)
	return mid.Add(time.Minute) // small margin
}
