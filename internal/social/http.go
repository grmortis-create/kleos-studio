package social

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // cover probes
	_ "image/png"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	_ "golang.org/x/image/webp"
)

// Hosts are the API base URLs (no trailing slash). Tests point them at
// httptest servers.
var Hosts = struct {
	InstagramWWW   string // OAuth dialog
	InstagramAPI   string // short-lived token exchange
	InstagramGraph string // Instagram Login Graph API
	FacebookWWW    string // Facebook Login dialog
	FacebookGraph  string // Facebook Graph API (Business Discovery)
	TikTokWWW      string // Login Kit dialog
	TikTokAPI      string // TikTok API v2
}{
	InstagramWWW:   "https://www.instagram.com",
	InstagramAPI:   "https://api.instagram.com",
	InstagramGraph: "https://graph.instagram.com",
	FacebookWWW:    "https://www.facebook.com",
	FacebookGraph:  "https://graph.facebook.com",
	TikTokWWW:      "https://www.tiktok.com",
	TikTokAPI:      "https://open.tiktokapis.com",
}

// GraphVersion is the Meta Graph API version used for Instagram and Facebook.
const GraphVersion = "v26.0"

// HTTP is the client used for every platform call.
var HTTP = &http.Client{Timeout: 60 * time.Second}

// ErrUnauthorized means the stored token is no longer valid: the account
// must be connected again.
var ErrUnauthorized = errors.New("the connection expired or was revoked - connect the account again")

// ErrNotConfigured means the developer app (id / secret) is missing.
var ErrNotConfigured = errors.New("the developer app is not configured")

// APIError is an error answer of a platform API.
type APIError struct {
	Platform string
	Status   int
	Code     string // Meta numeric code, TikTok / OAuth error code
	Subcode  int
	Message  string
	auth     bool
}

func (e *APIError) Error() string {
	msg := e.Message
	if msg == "" {
		msg = http.StatusText(e.Status)
	}
	if e.Code != "" {
		return fmt.Sprintf("%s: %s (code %s)", e.Platform, msg, e.Code)
	}
	return fmt.Sprintf("%s: %s", e.Platform, msg)
}

// Unwrap makes errors.Is(err, ErrUnauthorized) true for token errors.
func (e *APIError) Unwrap() error {
	if e.auth {
		return ErrUnauthorized
	}
	return nil
}

// metaCode returns the numeric Meta error code (0 when not a Meta error).
func metaCode(err error) int {
	var ae *APIError
	if errors.As(err, &ae) {
		n, _ := strconv.Atoi(ae.Code)
		return n
	}
	return 0
}

// fieldError reports whether a Graph API call failed because of the fields
// or parameters it asked for (code 100 / HTTP 400), not because of the token.
func fieldError(err error) bool {
	var ae *APIError
	if !errors.As(err, &ae) || ae.auth {
		return false
	}
	return ae.Code == "100" || ae.Status == http.StatusBadRequest
}

// parseError reads the error answers of Meta and TikTok:
//
//	Meta Graph:     {"error":{"message","type","code","error_subcode"}}
//	Instagram auth: {"error_type","code","error_message"}
//	TikTok OAuth:   {"error":"invalid_grant","error_description"}
//	TikTok API:     {"error":{"code":"access_token_invalid","message"}}
func parseError(platform string, status int, body []byte) *APIError {
	e := &APIError{Platform: platform, Status: status}
	var raw struct {
		Error        json.RawMessage `json:"error"`
		ErrorType    string          `json:"error_type"`
		ErrorMessage string          `json:"error_message"`
		Code         json.RawMessage `json:"code"`
		Description  string          `json:"error_description"`
	}
	if json.Unmarshal(body, &raw) != nil {
		e.Message = strings.TrimSpace(trimRunes(string(body), 200))
		e.auth = status == http.StatusUnauthorized
		return e
	}
	if len(raw.Error) > 0 && raw.Error[0] == '{' {
		var obj struct {
			Message string          `json:"message"`
			Type    string          `json:"type"`
			Code    json.RawMessage `json:"code"`
			Subcode int             `json:"error_subcode"`
			User    string          `json:"error_user_msg"`
		}
		_ = json.Unmarshal(raw.Error, &obj)
		e.Message, e.Code, e.Subcode = obj.Message, rawCode(obj.Code), obj.Subcode
		if obj.User != "" {
			e.Message = obj.User
		}
	} else if len(raw.Error) > 0 {
		var code string
		_ = json.Unmarshal(raw.Error, &code)
		e.Code, e.Message = code, raw.Description
	} else {
		e.Code, e.Message = rawCode(raw.Code), raw.ErrorMessage
		if raw.ErrorType != "" && e.Message == "" {
			e.Message = raw.ErrorType
		}
	}
	switch e.Code {
	case "190", "102", "access_token_invalid", "access_token_expired", "invalid_grant", "scope_not_authorized", "token_expired":
		e.auth = true
	}
	if status == http.StatusUnauthorized {
		e.auth = true
	}
	return e
}

func rawCode(m json.RawMessage) string {
	s := strings.TrimSpace(string(m))
	return strings.Trim(s, `"`)
}

// redact drops the request URL from transport errors: Graph API URLs carry
// the access token and app secret as query parameters.
func redact(platform string, err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return fmt.Errorf("%s: request failed: %w", platform, ue.Err)
	}
	return fmt.Errorf("%s: %w", platform, err)
}

// do sends a request and decodes a JSON answer into out (when non-nil).
func do(req *http.Request, platform string, out any) error {
	req.Header.Set("Accept", "application/json")
	resp, err := HTTP.Do(req)
	if err != nil {
		return redact(platform, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return redact(platform, err)
	}
	if resp.StatusCode >= 400 {
		return parseError(platform, resp.StatusCode, body)
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("%s: unexpected answer: %w", platform, err)
	}
	return nil
}

func newGet(ctx context.Context, u string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, redact("request", err)
	}
	return req, nil
}

func getJSON(ctx context.Context, platform, u string, out any) error {
	req, err := newGet(ctx, u)
	if err != nil {
		return err
	}
	return do(req, platform, out)
}

func postForm(ctx context.Context, platform, u string, form url.Values, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, strings.NewReader(form.Encode()))
	if err != nil {
		return redact(platform, err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return do(req, platform, out)
}

func postJSON(ctx context.Context, platform, u, bearer string, body, out any) error {
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(b))
	if err != nil {
		return redact(platform, err)
	}
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	return do(req, platform, out)
}

// metaTime parses Meta timestamps ("2026-01-02T15:04:05+0000").
func metaTime(s string) time.Time {
	for _, layout := range []string{"2006-01-02T15:04:05-0700", time.RFC3339} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}

// probeSize reads the pixel size of a cover image from its first 256 KB
// (JPEG / PNG / WebP headers). Errors return 0, 0.
func probeSize(ctx context.Context, u string) (int, int) {
	if u == "" {
		return 0, 0
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return 0, 0
	}
	req.Header.Set("Range", "bytes=0-262143")
	resp, err := HTTP.Do(req)
	if err != nil {
		return 0, 0
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return 0, 0
	}
	cfg, _, err := image.DecodeConfig(io.LimitReader(resp.Body, 256<<10))
	if err != nil {
		return 0, 0
	}
	return cfg.Width, cfg.Height
}
