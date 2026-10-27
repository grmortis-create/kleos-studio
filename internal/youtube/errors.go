package youtube

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// Sentinel errors. Use errors.Is to test for them.
var (
	// ErrQuotaExceeded means the Data API daily quota (10,000 units by default) is used up.
	ErrQuotaExceeded = errors.New("youtube: Data API daily quota exceeded (resets at midnight Pacific Time)")
	// ErrKeyInvalid means the Data API key was rejected.
	ErrKeyInvalid = errors.New("youtube: Data API key is invalid or expired")
	// ErrAccessNotConfigured means the key's Google Cloud project has not enabled YouTube Data API v3.
	ErrAccessNotConfigured = errors.New("youtube: YouTube Data API v3 is not enabled for the API key's Google Cloud project")
	// ErrRateLimited means YouTube throttled us (HTTP 429 or rateLimitExceeded) even after retries.
	ErrRateLimited = errors.New("youtube: rate limited by YouTube, try again later")
	// ErrBlocked means YouTube answered with a consent wall or a bot check instead of data.
	ErrBlocked = errors.New("youtube: request blocked by YouTube (consent page or bot check)")
	// ErrNoAPIKey is returned by API-only operations when no key is configured.
	ErrNoAPIKey = errors.New("youtube: no Data API key configured")
	// ErrUnauthorized means the OAuth token is missing, expired or revoked.
	ErrUnauthorized = errors.New("youtube: OAuth token missing, expired or revoked - reconnect the account")
	// ErrForbidden means the OAuth account may not perform the action (not the owner, missing scope).
	ErrForbidden = errors.New("youtube: the connected account is not allowed to change this video")
	// ErrInvalidInput means the caller passed data YouTube would reject.
	ErrInvalidInput = errors.New("youtube: invalid input")
)

// APIError is an error returned by a Google API (Data API v3 or OAuth).
type APIError struct {
	Method  string // e.g. "videos.list"
	Status  int    // HTTP status
	Reason  string // e.g. "quotaExceeded", "keyInvalid", "API_KEY_INVALID"
	Message string
}

func (e *APIError) Error() string {
	msg := e.Message
	if msg == "" {
		msg = "request failed"
	}
	// Google messages contain HTML anchors ("<a href=...>quota</a>").
	msg = strings.TrimSpace(stripTags(msg))
	if hint := errorHints[e.Unwrap()]; hint != "" {
		msg += " (" + hint + ")"
	}
	if e.Reason != "" {
		return fmt.Sprintf("youtube %s: HTTP %d %s: %s", e.Method, e.Status, e.Reason, msg)
	}
	return fmt.Sprintf("youtube %s: HTTP %d: %s", e.Method, e.Status, msg)
}

// errorHints tell the user what to do about well-known API errors.
var errorHints = map[error]string{
	ErrQuotaExceeded:       "the 10,000 units/day quota is used up; it resets at midnight Pacific Time, keyless mode keeps working",
	ErrKeyInvalid:          "check the YouTube Data API key in Settings",
	ErrAccessNotConfigured: "enable \"YouTube Data API v3\" in the Google Cloud project of the key",
	ErrUnauthorized:        "reconnect the YouTube account",
	ErrForbidden:           "the connected account must own the video / channel",
}

// Unwrap maps the Google error reason to one of the package sentinel errors.
func (e *APIError) Unwrap() error {
	r := strings.ToLower(e.Reason)
	m := strings.ToLower(e.Message)
	switch {
	case r == "quotaexceeded" || r == "dailylimitexceeded" || r == "dailylimitexceededunreg" ||
		strings.Contains(m, "exceeded your quota") || strings.Contains(m, "quota exceeded"):
		return ErrQuotaExceeded
	case r == "keyinvalid" || r == "api_key_invalid" || r == "keyexpired" || r == "api_key_expired" ||
		strings.Contains(m, "api key not valid") || strings.Contains(m, "api key expired"):
		return ErrKeyInvalid
	case r == "accessnotconfigured" || r == "service_disabled" || strings.Contains(m, "has not been used in project") ||
		strings.Contains(m, "it is disabled"):
		return ErrAccessNotConfigured
	case r == "ratelimitexceeded" || r == "userratelimitexceeded" || e.Status == 429:
		return ErrRateLimited
	case e.Status == 401 || r == "autherror" || r == "unauthorized" || r == "invalid_grant" || r == "unauthenticated":
		return ErrUnauthorized
	case r == "forbidden" || r == "insufficientpermissions" || r == "access_token_scope_insufficient" ||
		r == "youtubesignuprequired":
		return ErrForbidden
	case e.Status == 404 || strings.HasSuffix(r, "notfound"):
		return ErrNotFound
	}
	return nil
}

// parseAPIError decodes a Google JSON error body. It always returns a non-nil *APIError.
func parseAPIError(method string, status int, body []byte) *APIError {
	e := &APIError{Method: method, Status: status}
	var env struct {
		Error json.RawMessage `json:"error"`
		// OAuth token endpoint: {"error":"invalid_grant","error_description":"..."}
		ErrorDescription string `json:"error_description"`
	}
	if err := json.Unmarshal(body, &env); err != nil || len(env.Error) == 0 {
		e.Message = strings.TrimSpace(truncate(string(body), 300))
		return e
	}
	var code string
	if err := json.Unmarshal(env.Error, &code); err == nil {
		e.Reason = code
		e.Message = env.ErrorDescription
		return e
	}
	var g struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Status  string `json:"status"`
		Errors  []struct {
			Reason  string `json:"reason"`
			Message string `json:"message"`
			Domain  string `json:"domain"`
		} `json:"errors"`
		Details []struct {
			Type   string `json:"@type"`
			Reason string `json:"reason"`
		} `json:"details"`
	}
	if err := json.Unmarshal(env.Error, &g); err != nil {
		e.Message = truncate(string(body), 300)
		return e
	}
	e.Message = g.Message
	// Precedence: a specific errors[].reason (quotaExceeded, keyInvalid ...),
	// then the ErrorInfo detail (API_KEY_INVALID ...), then a generic
	// errors[].reason (badRequest, forbidden), then the RPC status.
	generic := ""
	for _, it := range g.Errors {
		switch it.Reason {
		case "":
		case "badRequest", "forbidden", "invalid", "required":
			if generic == "" {
				generic = it.Reason
			}
		default:
			if e.Reason == "" {
				e.Reason = it.Reason
			}
		}
	}
	if e.Reason == "" {
		for _, d := range g.Details {
			if d.Reason != "" {
				e.Reason = d.Reason
				break
			}
		}
	}
	if e.Reason == "" {
		e.Reason = generic
	}
	if e.Reason == "" {
		e.Reason = g.Status
	}
	return e
}

func stripTags(s string) string {
	var b strings.Builder
	in := false
	for _, r := range s {
		switch {
		case r == '<':
			in = true
		case r == '>':
			in = false
		case !in:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// truncate shortens s to at most n bytes without splitting a UTF-8 character.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "..."
}
