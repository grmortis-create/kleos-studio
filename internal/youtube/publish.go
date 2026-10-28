package youtube

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

// Overridable OAuth / upload endpoints (tests point them at httptest servers).
var (
	oauthAuthEndpoint  = "https://accounts.google.com/o/oauth2/v2/auth"
	oauthTokenEndpoint = "https://oauth2.googleapis.com/token"
	uploadBase         = "https://www.googleapis.com/upload/youtube/v3"
	publishHTTP        = &http.Client{Timeout: 90 * time.Second}
)

// ErrNotImplemented is kept for compatibility with the contract stub; no
// function of this package returns it any more.
var ErrNotImplemented = errors.New("youtube: not implemented")

// ScopeYouTubeForceSSL lets the app read and edit the account's videos.
const ScopeYouTubeForceSSL = "https://www.googleapis.com/auth/youtube.force-ssl"

// Metadata limits enforced by YouTube.
const (
	MaxTitleRunes       = 100
	MaxDescriptionBytes = 5000
	MaxTagsChars        = 500
	MaxThumbnailBytes   = 2 << 20
)

// refreshMargin: tokens are refreshed this long before they expire.
const refreshMargin = 60 * time.Second

// OAuthApp is a Google OAuth client (web flow with a loopback redirect).
type OAuthApp struct {
	ClientID     string
	ClientSecret string
	RedirectURL  string // e.g. http://127.0.0.1:7654/api/youtube/oauth/callback
}

// Token is an OAuth token.
type Token struct {
	AccessToken  string    `json:"accessToken"`
	RefreshToken string    `json:"refreshToken"`
	Expiry       time.Time `json:"expiry"`
	Scope        string    `json:"scope"`
}

// Valid reports whether the access token exists and is not about to expire.
func (t *Token) Valid() bool {
	return t != nil && t.AccessToken != "" && (t.Expiry.IsZero() || time.Until(t.Expiry) > refreshMargin)
}

// AuthURL builds the consent URL: publishing (youtube.force-ssl) and the
// channel's real performance data (yt-analytics.readonly, youtube.readonly),
// offline access, consent prompt.
func (a OAuthApp) AuthURL(state string) string {
	q := url.Values{
		"client_id":              {a.ClientID},
		"redirect_uri":           {a.RedirectURL},
		"response_type":          {"code"},
		"scope":                  {strings.Join([]string{ScopeYouTubeForceSSL, ScopeAnalytics, ScopeYouTubeRead}, " ")},
		"access_type":            {"offline"},
		"prompt":                 {"consent"},
		"include_granted_scopes": {"true"},
	}
	if state != "" {
		q.Set("state", state)
	}
	return oauthAuthEndpoint + "?" + q.Encode()
}

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
	Scope        string `json:"scope"`
	TokenType    string `json:"token_type"`
}

func (a OAuthApp) tokenRequest(ctx context.Context, form url.Values) (*Token, error) {
	if a.ClientID == "" || a.ClientSecret == "" {
		return nil, fmt.Errorf("%w: OAuth client id / secret not configured", ErrInvalidInput)
	}
	form.Set("client_id", a.ClientID)
	form.Set("client_secret", a.ClientSecret)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, oauthTokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, fmt.Errorf("youtube oauth: build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := publishHTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("youtube oauth: token request: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("youtube oauth: read token response: %w", err)
	}
	if resp.StatusCode >= 400 {
		e := parseAPIError("oauth.token", resp.StatusCode, body)
		if e.Reason == "invalid_grant" {
			return nil, fmt.Errorf("%w: %s", ErrUnauthorized, e.Error())
		}
		return nil, e
	}
	var tr tokenResponse
	if err := json.Unmarshal(body, &tr); err != nil {
		return nil, fmt.Errorf("youtube oauth: decode token: %w", err)
	}
	if tr.AccessToken == "" {
		return nil, fmt.Errorf("youtube oauth: token response without access_token")
	}
	t := &Token{AccessToken: tr.AccessToken, RefreshToken: tr.RefreshToken, Scope: tr.Scope}
	if tr.ExpiresIn > 0 {
		t.Expiry = time.Now().Add(time.Duration(tr.ExpiresIn) * time.Second)
	}
	return t, nil
}

// Exchange trades an auth code for a token.
func (a OAuthApp) Exchange(ctx context.Context, code string) (*Token, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return nil, fmt.Errorf("%w: empty authorization code", ErrInvalidInput)
	}
	return a.tokenRequest(ctx, url.Values{
		"code":         {code},
		"redirect_uri": {a.RedirectURL},
		"grant_type":   {"authorization_code"},
	})
}

// Refresh refreshes an expired token (returns the same token if still valid).
// Tokens are refreshed 60 s before expiry. The refresh token is kept when
// Google does not send a new one.
func (a OAuthApp) Refresh(ctx context.Context, t *Token) (*Token, error) {
	if t == nil {
		return nil, fmt.Errorf("%w: no token", ErrUnauthorized)
	}
	if t.Valid() {
		return t, nil
	}
	if t.RefreshToken == "" {
		return nil, fmt.Errorf("%w: access token expired and no refresh token stored", ErrUnauthorized)
	}
	nt, err := a.tokenRequest(ctx, url.Values{
		"refresh_token": {t.RefreshToken},
		"grant_type":    {"refresh_token"},
	})
	if err != nil {
		return nil, err
	}
	if nt.RefreshToken == "" {
		nt.RefreshToken = t.RefreshToken
	}
	if nt.Scope == "" {
		nt.Scope = t.Scope
	}
	return nt, nil
}

// authedCall performs an authorized request against the Data API and decodes
// the JSON answer into out (when non-nil).
func authedCall(ctx context.Context, t *Token, method, rawURL, contentType string, body []byte, apiMethod string, out any) error {
	return authedCallClient(ctx, publishHTTP, t, method, rawURL, contentType, body, apiMethod, out)
}

func authedCallClient(ctx context.Context, hc *http.Client, t *Token, method, rawURL, contentType string, body []byte, apiMethod string, out any) error {
	if t == nil || t.AccessToken == "" {
		return fmt.Errorf("%w: no access token", ErrUnauthorized)
	}
	if !t.Expiry.IsZero() && time.Now().After(t.Expiry) {
		return fmt.Errorf("%w: access token expired at %s (call OAuthApp.Refresh first)", ErrUnauthorized, t.Expiry.Format(time.RFC3339))
	}
	var rdr io.Reader
	if body != nil {
		rdr = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, rdr)
	if err != nil {
		return fmt.Errorf("youtube %s: build request: %w", apiMethod, err)
	}
	req.Header.Set("Authorization", "Bearer "+t.AccessToken)
	req.Header.Set("Accept", "application/json")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := hc.Do(req)
	if err != nil {
		return fmt.Errorf("youtube %s: %w", apiMethod, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return fmt.Errorf("youtube %s: read response: %w", apiMethod, err)
	}
	if resp.StatusCode >= 400 {
		return parseAPIError(apiMethod, resp.StatusCode, data)
	}
	if out != nil && len(data) > 0 {
		if err := json.Unmarshal(data, out); err != nil {
			return fmt.Errorf("youtube %s: decode: %w", apiMethod, err)
		}
	}
	return nil
}

// MyChannel returns the channel of the authorized account.
func MyChannel(ctx context.Context, t *Token) (channelID, title string, err error) {
	var out apiChannelList
	u := apiBase + "/channels?" + url.Values{"part": {"snippet"}, "mine": {"true"}}.Encode()
	if err := authedCall(ctx, t, http.MethodGet, u, "", nil, "channels.list", &out); err != nil {
		return "", "", err
	}
	if len(out.Items) == 0 {
		return "", "", fmt.Errorf("%w: the Google account has no YouTube channel", ErrNotFound)
	}
	return out.Items[0].ID, out.Items[0].Snippet.Title, nil
}

// ValidateTitle checks YouTube's title rules: not empty, <= 100 characters,
// no "<" or ">".
func ValidateTitle(title string) error {
	if strings.TrimSpace(title) == "" {
		return fmt.Errorf("%w: title is empty", ErrInvalidInput)
	}
	if n := utf8.RuneCountInString(title); n > MaxTitleRunes {
		return fmt.Errorf("%w: title has %d characters (max %d)", ErrInvalidInput, n, MaxTitleRunes)
	}
	if strings.ContainsAny(title, "<>") {
		return fmt.Errorf("%w: title must not contain < or >", ErrInvalidInput)
	}
	return nil
}

// ValidateDescription checks YouTube's description rules: <= 5000 bytes, no "<" or ">".
func ValidateDescription(desc string) error {
	if n := len(desc); n > MaxDescriptionBytes {
		return fmt.Errorf("%w: description is %d bytes (max %d; Greek letters take 2 bytes each)", ErrInvalidInput, n, MaxDescriptionBytes)
	}
	if strings.ContainsAny(desc, "<>") {
		return fmt.Errorf("%w: description must not contain < or >", ErrInvalidInput)
	}
	return nil
}

// TagsLength returns the length YouTube counts for a tag list: characters of
// every tag, +2 for tags containing spaces (they are quoted), plus the commas
// between tags.
func TagsLength(tags []string) int {
	n := 0
	for i, t := range tags {
		n += utf8.RuneCountInString(t)
		if strings.ContainsAny(t, " \t") {
			n += 2
		}
		if i > 0 {
			n++
		}
	}
	return n
}

// CleanTags trims tags, drops empty ones and case-insensitive duplicates.
func CleanTags(tags []string) []string {
	out := make([]string, 0, len(tags))
	seen := map[string]bool{}
	for _, t := range tags {
		t = strings.Join(strings.Fields(t), " ")
		t = strings.Trim(t, ",")
		if t == "" {
			continue
		}
		k := strings.ToLower(t)
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, t)
	}
	return out
}

// ValidateTags checks YouTube's tag rules: total <= 500 characters, no "<" or ">".
func ValidateTags(tags []string) error {
	for _, t := range tags {
		if strings.ContainsAny(t, "<>") {
			return fmt.Errorf("%w: tag %q must not contain < or >", ErrInvalidInput, t)
		}
	}
	if n := TagsLength(tags); n > MaxTagsChars {
		return fmt.Errorf("%w: tags total %d characters (max %d, counting commas and quotes)", ErrInvalidInput, n, MaxTagsChars)
	}
	return nil
}

// writableSnippetFields are the snippet fields videos.update accepts; other
// fields of the current snippet (thumbnails, channelTitle ...) are read-only.
var writableSnippetFields = []string{"title", "description", "tags", "categoryId", "defaultLanguage", "defaultAudioLanguage"}

// UpdateVideoMetadata changes title / description / tags of a video the
// account owns. A nil pointer or nil slice keeps the current value. It must
// read the current snippet first, because videos.update replaces the snippet.
// An empty non-nil tags slice removes all tags.
func UpdateVideoMetadata(ctx context.Context, t *Token, videoID string, title, description *string, tags []string) error {
	if !IsVideoID(videoID) {
		return fmt.Errorf("%w: bad video id %q", ErrInvalidInput, videoID)
	}
	if title == nil && description == nil && tags == nil {
		return nil
	}
	if title != nil {
		tt := strings.TrimSpace(*title)
		title = &tt
		if err := ValidateTitle(*title); err != nil {
			return err
		}
	}
	if description != nil {
		if err := ValidateDescription(*description); err != nil {
			return err
		}
	}
	if tags != nil {
		tags = CleanTags(tags)
		if err := ValidateTags(tags); err != nil {
			return err
		}
	}

	// 1. read the current snippet
	var cur struct {
		Items []struct {
			ID      string         `json:"id"`
			Snippet map[string]any `json:"snippet"`
		} `json:"items"`
	}
	getURL := apiBase + "/videos?" + url.Values{"part": {"snippet"}, "id": {videoID}}.Encode()
	if err := authedCall(ctx, t, http.MethodGet, getURL, "", nil, "videos.list", &cur); err != nil {
		return err
	}
	if len(cur.Items) == 0 || cur.Items[0].Snippet == nil {
		return fmt.Errorf("%w: video %s (or not visible to this account)", ErrNotFound, videoID)
	}
	old := cur.Items[0].Snippet

	// 2. keep every writable field, change only what was provided
	snippet := map[string]any{}
	for _, k := range writableSnippetFields {
		if v, ok := old[k]; ok && v != nil {
			snippet[k] = v
		}
	}
	if title != nil {
		snippet["title"] = *title
	}
	if description != nil {
		snippet["description"] = *description
	}
	if tags != nil {
		snippet["tags"] = tags
	}
	if _, ok := snippet["categoryId"]; !ok {
		snippet["categoryId"] = "22" // required by videos.update; People & Blogs is YouTube's default
	}
	if s, _ := snippet["title"].(string); strings.TrimSpace(s) == "" {
		return fmt.Errorf("%w: video %s has no title to keep", ErrInvalidInput, videoID)
	}

	// 3. write it back
	body, err := json.Marshal(map[string]any{"id": videoID, "snippet": snippet})
	if err != nil {
		return fmt.Errorf("youtube videos.update: encode: %w", err)
	}
	putURL := apiBase + "/videos?" + url.Values{"part": {"snippet"}}.Encode()
	if err := authedCall(ctx, t, http.MethodPut, putURL, "application/json", body, "videos.update", nil); err != nil {
		return err
	}
	return nil
}

// SetThumbnail uploads a custom thumbnail (JPEG/PNG, <= 2 MB, 1280x720 recommended).
func SetThumbnail(ctx context.Context, t *Token, videoID string, image []byte, mime string) error {
	if !IsVideoID(videoID) {
		return fmt.Errorf("%w: bad video id %q", ErrInvalidInput, videoID)
	}
	if len(image) == 0 {
		return fmt.Errorf("%w: empty thumbnail image", ErrInvalidInput)
	}
	if len(image) > MaxThumbnailBytes {
		return fmt.Errorf("%w: thumbnail is %d bytes (max 2 MB)", ErrInvalidInput, len(image))
	}
	mime = strings.ToLower(strings.TrimSpace(mime))
	if i := strings.IndexByte(mime, ';'); i >= 0 {
		mime = strings.TrimSpace(mime[:i])
	}
	if mime == "" || mime == "application/octet-stream" {
		mime = http.DetectContentType(image)
	}
	switch mime {
	case "image/jpg", "image/pjpeg":
		mime = "image/jpeg"
	case "image/x-png":
		mime = "image/png"
	}
	if mime != "image/jpeg" && mime != "image/png" {
		return fmt.Errorf("%w: thumbnail must be JPEG or PNG (got %s)", ErrInvalidInput, mime)
	}
	u := uploadBase + "/thumbnails/set?" + url.Values{"videoId": {videoID}, "uploadType": {"media"}}.Encode()
	err := authedCall(ctx, t, http.MethodPost, u, mime, image, "thumbnails.set", nil)
	var ae *APIError
	if errors.As(err, &ae) && ae.Status == http.StatusForbidden && strings.Contains(strings.ToLower(ae.Message), "custom") {
		return fmt.Errorf("%w: %s (custom thumbnails need a verified channel)", ErrForbidden, ae.Message)
	}
	return err
}
