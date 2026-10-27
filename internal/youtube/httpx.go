package youtube

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	// desktopUA is a current desktop Chrome user agent (YouTube serves the
	// full WEB experience to it).
	desktopUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/141.0.0.0 Safari/537.36"
	// consentCookies skip the EU consent interstitial (consent.youtube.com),
	// which Greek / EU IPs get otherwise.
	consentCookies = "SOCS=CAI; CONSENT=YES+cb.20250101-00-p0.en+FX+000"
	maxBodyBytes   = 24 << 20
)

// httpResult is a fully read HTTP response.
type httpResult struct {
	status   int
	body     []byte
	header   http.Header
	finalURL *url.URL
}

type sendOpts struct {
	keyless    bool // count as keyless request and use the keyless concurrency limit
	noRedirect bool // do not follow redirects
	retries    int  // extra attempts on 429 / 5xx / network errors (default 3)
	headOnly   bool // do not read the body
}

// send performs an HTTP request with retries (exponential backoff with jitter,
// honoring Retry-After) on 429 / 5xx / transient network errors. The body is
// re-sent on each attempt. Context cancellation stops everything immediately.
func (c *Client) send(ctx context.Context, method, rawURL string, body []byte, hdr http.Header, o sendOpts) (*httpResult, error) {
	c.init()
	retries := o.retries
	if retries == 0 {
		retries = 3
	}
	if retries < 0 {
		retries = 0
	}
	hc := c.hc
	if o.noRedirect {
		hc = c.hcNoRedirect
	}
	var lastErr error
	for attempt := 0; attempt <= retries; attempt++ {
		if attempt > 0 {
			wait := backoff(attempt, lastErr)
			if err := sleepCtx(ctx, wait); err != nil {
				return nil, err
			}
		}
		res, retry, err := c.sendOnce(ctx, hc, method, rawURL, body, hdr, o)
		if err == nil {
			return res, nil
		}
		lastErr = err
		if !retry || ctx.Err() != nil {
			break
		}
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return nil, lastErr
}

// retryAfterError carries a server-provided wait time.
type retryAfterError struct {
	status int
	wait   time.Duration
}

func (e *retryAfterError) Error() string {
	if e.status == http.StatusTooManyRequests {
		return "youtube: HTTP 429 too many requests"
	}
	return fmt.Sprintf("youtube: HTTP %d", e.status)
}

func (e *retryAfterError) Unwrap() error {
	if e.status == http.StatusTooManyRequests {
		return ErrRateLimited
	}
	return nil
}

func (c *Client) sendOnce(ctx context.Context, hc *http.Client, method, rawURL string, body []byte, hdr http.Header, o sendOpts) (*httpResult, bool, error) {
	if o.keyless {
		select {
		case c.sem <- struct{}{}:
		case <-ctx.Done():
			return nil, false, ctx.Err()
		}
		defer func() { <-c.sem }()
		c.countKeyless()
	}
	var rdr io.Reader
	if body != nil {
		rdr = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, rdr)
	if err != nil {
		return nil, false, fmt.Errorf("youtube: build request: %w", err)
	}
	for k, vs := range hdr {
		for _, v := range vs {
			req.Header.Add(k, v)
		}
	}
	resp, err := hc.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, false, ctx.Err()
		}
		return nil, true, fmt.Errorf("youtube: %s %s: %w", method, redactURL(rawURL), err)
	}
	defer resp.Body.Close()
	var data []byte
	if !o.headOnly {
		data, err = io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
		if err != nil {
			if ctx.Err() != nil {
				return nil, false, ctx.Err()
			}
			return nil, true, fmt.Errorf("youtube: read %s: %w", redactURL(rawURL), err)
		}
	} else {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	}
	switch resp.StatusCode {
	case http.StatusTooManyRequests, http.StatusInternalServerError, http.StatusBadGateway,
		http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return nil, true, &retryAfterError{status: resp.StatusCode, wait: parseRetryAfter(resp.Header.Get("Retry-After"))}
	}
	res := &httpResult{status: resp.StatusCode, body: data, header: resp.Header, finalURL: resp.Request.URL}
	if res.finalURL != nil && strings.Contains(res.finalURL.Host, "consent.") {
		return nil, false, fmt.Errorf("%w: redirected to %s", ErrBlocked, res.finalURL.Host)
	}
	return res, false, nil
}

func backoff(attempt int, lastErr error) time.Duration {
	var ra *retryAfterError
	if errors.As(lastErr, &ra) && ra.wait > 0 {
		return min(ra.wait, 15*time.Second)
	}
	base := 600 * time.Millisecond << (attempt - 1)
	jitter := time.Duration(rand.Int64N(int64(300 * time.Millisecond)))
	return min(base+jitter, 10*time.Second)
}

func parseRetryAfter(v string) time.Duration {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0
	}
	if n, err := strconv.Atoi(v); err == nil && n >= 0 {
		return time.Duration(n) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil {
		return time.Until(t)
	}
	return 0
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// redactURL removes API keys / tokens from URLs used in error messages.
func redactURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "<url>"
	}
	q := u.Query()
	for _, k := range []string{"key", "access_token", "client_secret", "code", "refresh_token"} {
		if q.Has(k) {
			q.Set(k, "REDACTED")
		}
	}
	u.RawQuery = q.Encode()
	return u.String()
}

// webHeaders are the headers of a desktop browser visiting youtube.com.
func webHeaders() http.Header {
	h := http.Header{}
	h.Set("User-Agent", desktopUA)
	h.Set("Accept-Language", "en-US,en;q=0.9,el;q=0.8")
	h.Set("Cookie", consentCookies)
	return h
}
