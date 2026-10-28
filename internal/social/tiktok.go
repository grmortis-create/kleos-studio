package social

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// TTScopes are the Login Kit scopes asked from a creator (read-only).
const TTScopes = "user.info.basic,user.info.profile,user.info.stats,video.list"

// TTApp is a TikTok Login Kit app (desktop: loopback redirect + PKCE).
type TTApp struct {
	ClientKey    string
	ClientSecret string
	RedirectURI  string // http://127.0.0.1:<port>/api/social/oauth/tiktok/callback
}

// TTToken is a TikTok user token: access 24 hours, refresh 365 days.
type TTToken struct {
	AccessToken      string    `json:"accessToken"`
	RefreshToken     string    `json:"refreshToken"`
	OpenID           string    `json:"openId"`
	Scope            string    `json:"scope"`
	ExpiresAt        time.Time `json:"expiresAt"`
	RefreshExpiresAt time.Time `json:"refreshExpiresAt"`
}

// Valid reports whether the access token can be used for another minute.
func (t *TTToken) Valid(now time.Time) bool {
	return t != nil && t.AccessToken != "" && (t.ExpiresAt.IsZero() || t.ExpiresAt.Sub(now) > time.Minute)
}

func (a TTApp) check() error {
	if a.ClientKey == "" || a.ClientSecret == "" {
		return fmt.Errorf("%w: add the TikTok client key and secret in Settings → Social", ErrNotConfigured)
	}
	return nil
}

// AuthURL is the TikTok consent dialog with a PKCE challenge (hex SHA-256).
func (a TTApp) AuthURL(state, verifier string) string {
	q := url.Values{
		"client_key":            {a.ClientKey},
		"scope":                 {TTScopes},
		"response_type":         {"code"},
		"redirect_uri":          {a.RedirectURI},
		"state":                 {state},
		"code_challenge":        {ChallengeHex(verifier)},
		"code_challenge_method": {"S256"},
	}
	return Hosts.TikTokWWW + "/v2/auth/authorize/?" + q.Encode()
}

type ttTokenResponse struct {
	AccessToken      string `json:"access_token"`
	ExpiresIn        int64  `json:"expires_in"`
	OpenID           string `json:"open_id"`
	RefreshToken     string `json:"refresh_token"`
	RefreshExpiresIn int64  `json:"refresh_expires_in"`
	Scope            string `json:"scope"`
	TokenType        string `json:"token_type"`
	Error            string `json:"error"`
	Description      string `json:"error_description"`
}

func (a TTApp) token(ctx context.Context, form url.Values) (*TTToken, error) {
	if err := a.check(); err != nil {
		return nil, err
	}
	form.Set("client_key", a.ClientKey)
	form.Set("client_secret", a.ClientSecret)
	var tr ttTokenResponse
	if err := postForm(ctx, "tiktok", Hosts.TikTokAPI+"/v2/oauth/token/", form, &tr); err != nil {
		return nil, err
	}
	if tr.Error != "" || tr.AccessToken == "" {
		e := &APIError{Platform: "tiktok", Status: 400, Code: tr.Error, Message: tr.Description}
		if e.Message == "" && e.Code == "" {
			e.Message = "token answer without access_token"
		}
		e.auth = tr.Error == "invalid_grant"
		return nil, e
	}
	now := time.Now().UTC()
	t := &TTToken{AccessToken: tr.AccessToken, RefreshToken: tr.RefreshToken, OpenID: tr.OpenID, Scope: tr.Scope}
	if tr.ExpiresIn > 0 {
		t.ExpiresAt = now.Add(time.Duration(tr.ExpiresIn) * time.Second)
	}
	if tr.RefreshExpiresIn > 0 {
		t.RefreshExpiresAt = now.Add(time.Duration(tr.RefreshExpiresIn) * time.Second)
	}
	return t, nil
}

// Exchange trades the code (and the PKCE verifier) for a token.
func (a TTApp) Exchange(ctx context.Context, code, verifier string) (*TTToken, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return nil, errors.New("tiktok: empty authorization code")
	}
	return a.token(ctx, url.Values{
		"code":          {code},
		"grant_type":    {"authorization_code"},
		"redirect_uri":  {a.RedirectURI},
		"code_verifier": {verifier},
	})
}

// Refresh renews an expired access token. TikTok may return a new refresh
// token: the caller must store the returned token.
func (a TTApp) Refresh(ctx context.Context, t *TTToken) (*TTToken, error) {
	now := time.Now()
	if t.Valid(now) {
		return t, nil
	}
	if t.RefreshToken == "" || (!t.RefreshExpiresAt.IsZero() && now.After(t.RefreshExpiresAt)) {
		return nil, fmt.Errorf("tiktok: %w", ErrUnauthorized)
	}
	nt, err := a.token(ctx, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {t.RefreshToken}})
	if err != nil {
		return nil, err
	}
	if nt.RefreshToken == "" {
		nt.RefreshToken, nt.RefreshExpiresAt = t.RefreshToken, t.RefreshExpiresAt
	}
	if nt.OpenID == "" {
		nt.OpenID = t.OpenID
	}
	return nt, nil
}

// Revoke invalidates the token at TikTok (disconnect).
func (a TTApp) Revoke(ctx context.Context, t *TTToken) error {
	if err := a.check(); err != nil {
		return err
	}
	return postForm(ctx, "tiktok", Hosts.TikTokAPI+"/v2/oauth/revoke/", url.Values{
		"client_key": {a.ClientKey}, "client_secret": {a.ClientSecret}, "token": {t.AccessToken},
	}, nil)
}

// ttEnvelope is the shape of every TikTok API v2 answer.
type ttEnvelope[T any] struct {
	Data  T `json:"data"`
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		LogID   string `json:"log_id"`
	} `json:"error"`
}

func (e *ttEnvelope[T]) err() error {
	if e.Error.Code == "" || e.Error.Code == "ok" {
		return nil
	}
	ae := &APIError{Platform: "tiktok", Status: 400, Code: e.Error.Code, Message: e.Error.Message}
	switch e.Error.Code {
	case "access_token_invalid", "scope_not_authorized", "token_expired":
		ae.auth = true
	}
	return ae
}

const ttUserFields = "open_id,union_id,avatar_url,display_name,bio_description,profile_deep_link,is_verified,username,follower_count,following_count,likes_count,video_count"

type ttUser struct {
	OpenID          string `json:"open_id"`
	AvatarURL       string `json:"avatar_url"`
	DisplayName     string `json:"display_name"`
	BioDescription  string `json:"bio_description"`
	ProfileDeepLink string `json:"profile_deep_link"`
	IsVerified      bool   `json:"is_verified"`
	Username        string `json:"username"`
	FollowerCount   int64  `json:"follower_count"`
	FollowingCount  int64  `json:"following_count"`
	LikesCount      int64  `json:"likes_count"`
	VideoCount      int64  `json:"video_count"`
}

// TTUserInfo reads the connected profile.
func TTUserInfo(ctx context.Context, tok *TTToken) (Account, error) {
	var env ttEnvelope[struct {
		User ttUser `json:"user"`
	}]
	req := Hosts.TikTokAPI + "/v2/user/info/?" + url.Values{"fields": {ttUserFields}}.Encode()
	if err := getBearer(ctx, req, tok.AccessToken, &env); err != nil {
		return Account{}, err
	}
	if err := env.err(); err != nil {
		return Account{}, err
	}
	u := env.Data.User
	acc := Account{Platform: TikTok, PlatformID: u.OpenID, Handle: NormalizeHandle(u.Username), DisplayName: u.DisplayName,
		Bio: u.BioDescription, AvatarURL: u.AvatarURL, ProfileURL: ProfileURL(TikTok, u.Username),
		Followers: u.FollowerCount, Following: u.FollowingCount, Posts: u.VideoCount, Likes: u.LikesCount,
		Verified: u.IsVerified, Source: SourceOAuth, Connected: true, FetchedAt: time.Now().UTC()}
	if acc.ProfileURL == "" {
		acc.ProfileURL = u.ProfileDeepLink
	}
	return acc, nil
}

func getBearer(ctx context.Context, u, token string, out any) error {
	req, err := newGet(ctx, u)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	return do(req, "tiktok", out)
}

const ttVideoFields = "id,create_time,cover_image_url,share_url,video_description,duration,height,width,title,like_count,comment_count,share_count,view_count"

type ttVideo struct {
	ID               string  `json:"id"`
	CreateTime       int64   `json:"create_time"`
	CoverImageURL    string  `json:"cover_image_url"`
	ShareURL         string  `json:"share_url"`
	VideoDescription string  `json:"video_description"`
	Duration         float64 `json:"duration"`
	Height           int     `json:"height"`
	Width            int     `json:"width"`
	Title            string  `json:"title"`
	LikeCount        int64   `json:"like_count"`
	CommentCount     int64   `json:"comment_count"`
	ShareCount       int64   `json:"share_count"`
	ViewCount        int64   `json:"view_count"`
}

// TTVideos lists the latest public videos (newest first, 20 per page).
func TTVideos(ctx context.Context, tok *TTToken, limit int) ([]Post, error) {
	if limit <= 0 {
		limit = 50
	}
	u := Hosts.TikTokAPI + "/v2/video/list/?" + url.Values{"fields": {ttVideoFields}}.Encode()
	var out []Post
	var cursor int64
	for page := 0; len(out) < limit && page < 10; page++ {
		body := map[string]any{"max_count": min(20, limit-len(out))}
		if cursor > 0 {
			body["cursor"] = cursor
		}
		var env ttEnvelope[struct {
			Videos  []ttVideo `json:"videos"`
			Cursor  int64     `json:"cursor"`
			HasMore bool      `json:"has_more"`
		}]
		if err := postJSON(ctx, "tiktok", u, tok.AccessToken, body, &env); err != nil {
			if len(out) > 0 && !errors.Is(err, ErrUnauthorized) {
				break
			}
			return nil, err
		}
		if err := env.err(); err != nil {
			return nil, err
		}
		now := time.Now().UTC()
		for _, v := range env.Data.Videos {
			caption := v.VideoDescription
			if caption == "" {
				caption = v.Title
			}
			out = append(out, Post{ID: v.ID, Platform: TikTok, Kind: KindVideo, Caption: caption, Permalink: v.ShareURL,
				CoverURL: v.CoverImageURL, DurationSec: v.Duration, Width: v.Width, Height: v.Height,
				PostedAt: time.Unix(v.CreateTime, 0).UTC(), Views: v.ViewCount, Likes: v.LikeCount, Comments: v.CommentCount,
				Shares: v.ShareCount, HasCounts: true, Source: SourceOAuth, FetchedAt: now})
		}
		if !env.Data.HasMore || env.Data.Cursor == 0 || len(env.Data.Videos) == 0 {
			break
		}
		cursor = env.Data.Cursor
	}
	return out, nil
}

// FetchTikTok reads the profile and the latest `limit` videos.
func FetchTikTok(ctx context.Context, tok *TTToken, limit int) (*Fetched, error) {
	acc, err := TTUserInfo(ctx, tok)
	if err != nil {
		return nil, err
	}
	if !tok.RefreshExpiresAt.IsZero() {
		exp := tok.RefreshExpiresAt
		acc.TokenExpiresAt = &exp
	}
	posts, err := TTVideos(ctx, tok, limit)
	if err != nil {
		if errors.Is(err, ErrUnauthorized) {
			return nil, err
		}
		return &Fetched{Account: acc, Warnings: []string{"videos: " + err.Error()}}, nil
	}
	return &Fetched{Account: acc, Posts: posts}, nil
}
