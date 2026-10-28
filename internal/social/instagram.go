package social

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// IGScopes are the permissions asked from a creator (read-only: profile,
// media and insights; nothing is ever posted).
const IGScopes = "instagram_business_basic,instagram_business_manage_insights"

// IGApp is an app of the "Instagram API with Instagram Login".
type IGApp struct {
	AppID       string
	AppSecret   string
	RedirectURI string // the relay page, or the studio's own callback
}

// IGToken is a long-lived Instagram User access token (60 days, refreshable
// once it is 24 hours old).
type IGToken struct {
	AccessToken string    `json:"accessToken"`
	UserID      string    `json:"userId"`
	Permissions []string  `json:"permissions,omitempty"`
	IssuedAt    time.Time `json:"issuedAt"`
	ExpiresAt   time.Time `json:"expiresAt"`
}

// Expired reports whether the token can no longer be used.
func (t *IGToken) Expired(now time.Time) bool {
	return t == nil || t.AccessToken == "" || (!t.ExpiresAt.IsZero() && !now.Before(t.ExpiresAt))
}

// CanRefresh: Instagram refreshes long-lived tokens that are at least 24 hours
// old and not expired.
func (t *IGToken) CanRefresh(now time.Time) bool {
	return !t.Expired(now) && now.Sub(t.IssuedAt) >= 24*time.Hour
}

// AuthURL is the Instagram consent dialog.
func (a IGApp) AuthURL(state string) string {
	q := url.Values{
		"client_id":     {a.AppID},
		"redirect_uri":  {a.RedirectURI},
		"response_type": {"code"},
		"scope":         {IGScopes},
		"state":         {state},
	}
	return Hosts.InstagramWWW + "/oauth/authorize?" + q.Encode()
}

func (a IGApp) check() error {
	if a.AppID == "" || a.AppSecret == "" {
		return fmt.Errorf("%w: add the Instagram app id and secret in Settings → Social", ErrNotConfigured)
	}
	return nil
}

// Exchange trades an authorization code for a long-lived token (code ->
// short-lived token, 1 hour -> long-lived token, 60 days).
func (a IGApp) Exchange(ctx context.Context, code string) (*IGToken, error) {
	if err := a.check(); err != nil {
		return nil, err
	}
	code = strings.TrimSuffix(strings.TrimSpace(code), "#_")
	if code == "" {
		return nil, errors.New("instagram: empty authorization code")
	}
	var raw json.RawMessage
	err := postForm(ctx, "instagram", Hosts.InstagramAPI+"/oauth/access_token", url.Values{
		"client_id":     {a.AppID},
		"client_secret": {a.AppSecret},
		"grant_type":    {"authorization_code"},
		"redirect_uri":  {a.RedirectURI},
		"code":          {code},
	}, &raw)
	if err != nil {
		return nil, err
	}
	short, err := parseShortToken(raw)
	if err != nil {
		return nil, err
	}
	q := url.Values{"grant_type": {"ig_exchange_token"}, "client_secret": {a.AppSecret}, "access_token": {short.AccessToken}}
	long, err := longToken(ctx, Hosts.InstagramGraph+"/access_token?"+q.Encode())
	if err != nil {
		return nil, err
	}
	long.UserID, long.Permissions = short.UserID, short.Permissions
	return long, nil
}

// parseShortToken accepts the flat answer and the {"data":[...]} form.
func parseShortToken(raw json.RawMessage) (*IGToken, error) {
	type item struct {
		AccessToken string          `json:"access_token"`
		UserID      json.RawMessage `json:"user_id"`
		Permissions any             `json:"permissions"`
	}
	var flat item
	_ = json.Unmarshal(raw, &flat)
	if flat.AccessToken == "" {
		var wrapped struct {
			Data []item `json:"data"`
		}
		if json.Unmarshal(raw, &wrapped) == nil && len(wrapped.Data) > 0 {
			flat = wrapped.Data[0]
		}
	}
	if flat.AccessToken == "" {
		return nil, errors.New("instagram: token answer without access_token")
	}
	t := &IGToken{AccessToken: flat.AccessToken, UserID: rawCode(flat.UserID)}
	switch p := flat.Permissions.(type) {
	case string:
		t.Permissions = splitList(p)
	case []any:
		for _, x := range p {
			if s, ok := x.(string); ok {
				t.Permissions = append(t.Permissions, s)
			}
		}
	}
	return t, nil
}

func splitList(s string) []string {
	var out []string
	for _, x := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' }) {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	return out
}

func longToken(ctx context.Context, u string) (*IGToken, error) {
	var tr struct {
		AccessToken string `json:"access_token"`
		TokenType   string `json:"token_type"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	if err := getJSON(ctx, "instagram", u, &tr); err != nil {
		return nil, err
	}
	if tr.AccessToken == "" {
		return nil, errors.New("instagram: token answer without access_token")
	}
	now := time.Now().UTC()
	t := &IGToken{AccessToken: tr.AccessToken, IssuedAt: now}
	if tr.ExpiresIn > 0 {
		t.ExpiresAt = now.Add(time.Duration(tr.ExpiresIn) * time.Second)
	}
	return t, nil
}

// RefreshIG renews a long-lived token for another 60 days. Tokens younger than
// 24 hours are returned unchanged (Instagram refuses to refresh them).
func RefreshIG(ctx context.Context, t *IGToken) (*IGToken, error) {
	now := time.Now()
	if t.Expired(now) {
		return nil, fmt.Errorf("instagram: %w", ErrUnauthorized)
	}
	if !t.CanRefresh(now) {
		return t, nil
	}
	q := url.Values{"grant_type": {"ig_refresh_token"}, "access_token": {t.AccessToken}}
	nt, err := longToken(ctx, Hosts.InstagramGraph+"/refresh_access_token?"+q.Encode())
	if err != nil {
		return nil, err
	}
	nt.UserID, nt.Permissions = t.UserID, t.Permissions
	return nt, nil
}

func igURL(path string, q url.Values) string {
	return Hosts.InstagramGraph + "/" + GraphVersion + "/" + strings.TrimPrefix(path, "/") + "?" + q.Encode()
}

// ---------------------------------------------------------------------------
// profile, media, insights
// ---------------------------------------------------------------------------

type igProfile struct {
	ID                string          `json:"id"`
	UserID            json.RawMessage `json:"user_id"`
	Username          string          `json:"username"`
	Name              string          `json:"name"`
	AccountType       string          `json:"account_type"`
	ProfilePictureURL string          `json:"profile_picture_url"`
	FollowersCount    int64           `json:"followers_count"`
	FollowsCount      int64           `json:"follows_count"`
	MediaCount        int64           `json:"media_count"`
	Biography         string          `json:"biography"`
	Website           string          `json:"website"`
}

const igProfileFields = "user_id,username,name,account_type,profile_picture_url,followers_count,follows_count,media_count"

// IGProfile reads the connected account. Biography and website are asked
// too; if Instagram refuses those fields the profile is read without them.
// The answer may be a plain node or wrapped in {"data":[...]}.
func IGProfile(ctx context.Context, tok *IGToken) (Account, error) {
	read := func(fields string) (igProfile, error) {
		var raw json.RawMessage
		if err := getJSON(ctx, "instagram", igURL("me", url.Values{"fields": {fields}, "access_token": {tok.AccessToken}}), &raw); err != nil {
			return igProfile{}, err
		}
		var p igProfile
		_ = json.Unmarshal(raw, &p)
		if p.Username == "" && p.ID == "" {
			var w struct {
				Data []igProfile `json:"data"`
			}
			if json.Unmarshal(raw, &w) == nil && len(w.Data) > 0 {
				p = w.Data[0]
			}
		}
		return p, nil
	}
	p, err := read(igProfileFields + ",biography,website")
	if fieldError(err) {
		p, err = read(igProfileFields)
	}
	if err != nil {
		return Account{}, err
	}
	id := rawCode(p.UserID)
	if id == "" {
		id = p.ID
	}
	return Account{
		Platform: Instagram, PlatformID: id, Handle: NormalizeHandle(p.Username), DisplayName: p.Name,
		Bio: p.Biography, Website: p.Website, AvatarURL: p.ProfilePictureURL, ProfileURL: ProfileURL(Instagram, p.Username),
		Followers: p.FollowersCount, Following: p.FollowsCount, Posts: p.MediaCount,
		AccountType: igAccountType(p.AccountType), Source: SourceOAuth, Connected: true, FetchedAt: time.Now().UTC(),
	}, nil
}

func igAccountType(t string) string {
	switch strings.ToUpper(t) {
	case "BUSINESS":
		return TypeBusiness
	case "MEDIA_CREATOR", "CREATOR":
		return TypeCreator
	case "PERSONAL":
		return TypePersonal
	}
	return ""
}

type igMedia struct {
	ID               string `json:"id"`
	Caption          string `json:"caption"`
	MediaType        string `json:"media_type"`
	MediaProductType string `json:"media_product_type"`
	Permalink        string `json:"permalink"`
	ThumbnailURL     string `json:"thumbnail_url"`
	MediaURL         string `json:"media_url"`
	Timestamp        string `json:"timestamp"`
	LikeCount        *int64 `json:"like_count"`
	CommentsCount    *int64 `json:"comments_count"`
	ViewCount        *int64 `json:"view_count"`
}

func (m igMedia) post(source string) Post {
	at := metaTime(m.Timestamp)
	p := Post{ID: m.ID, Platform: Instagram, Kind: igKind(m.MediaType, m.MediaProductType, at), Caption: m.Caption,
		Permalink: m.Permalink, PostedAt: at, Source: source, FetchedAt: time.Now().UTC()}
	p.CoverURL = m.ThumbnailURL
	if p.CoverURL == "" && m.MediaType != "VIDEO" {
		p.CoverURL = m.MediaURL
	}
	if m.LikeCount != nil || m.CommentsCount != nil {
		p.HasCounts = true
	}
	if m.LikeCount != nil {
		p.Likes = *m.LikeCount
	}
	if m.CommentsCount != nil {
		p.Comments = *m.CommentsCount
	}
	if m.ViewCount != nil {
		p.Views = *m.ViewCount
	}
	return p
}

// reelsOnly: since July 2022 every new Instagram video post is a Reel, so a
// VIDEO without media_product_type (not returned on some API paths) is a Reel.
var reelsOnly = time.Date(2022, 7, 1, 0, 0, 0, 0, time.UTC)

func igKind(mediaType, product string, at time.Time) string {
	switch strings.ToUpper(product) {
	case "REELS":
		return KindReel
	case "STORY":
		return KindStory
	}
	switch strings.ToUpper(mediaType) {
	case "VIDEO":
		if product == "" && !at.IsZero() && at.After(reelsOnly) {
			return KindReel
		}
		return KindVideo
	case "CAROUSEL_ALBUM":
		return KindCarousel
	}
	return KindImage
}

type igPage struct {
	Data   []igMedia `json:"data"`
	Paging struct {
		Next string `json:"next"`
	} `json:"paging"`
}

// Media fields, richest first. Meta's reference marks caption and
// media_product_type as Facebook-Login-only; Instagram Login answers that ask
// for them may fail, so the list falls back step by step.
var igMediaFieldSets = []string{
	"id,caption,media_type,media_product_type,permalink,thumbnail_url,media_url,timestamp,like_count,comments_count",
	"id,caption,media_type,permalink,thumbnail_url,media_url,timestamp,like_count,comments_count",
	"id,media_type,permalink,thumbnail_url,media_url,timestamp,like_count,comments_count",
	"id,media_type,permalink,timestamp",
}

// IGMedia lists the latest posts of the connected account (newest first).
// noCaptions is true when Instagram did not return captions on this path.
func IGMedia(ctx context.Context, tok *IGToken, limit int) (posts []Post, noCaptions bool, err error) {
	if limit <= 0 {
		limit = 50
	}
	var first igPage
	fields := ""
	for _, fs := range igMediaFieldSets {
		q := url.Values{"fields": {fs}, "limit": {strconv.Itoa(min(limit, 50))}, "access_token": {tok.AccessToken}}
		first = igPage{}
		err = getJSON(ctx, "instagram", igURL("me/media", q), &first)
		if err == nil {
			fields = fs
			break
		}
		if !fieldError(err) {
			return nil, false, err
		}
	}
	if err != nil {
		return nil, false, err
	}
	noCaptions = !strings.Contains(fields, "caption")
	pg := first
	seen := map[string]bool{}
	// Meta: no "next" link means this is the last page.
	for page := 0; page < 10; page++ {
		for _, m := range pg.Data {
			if len(posts) < limit && m.ID != "" && !seen[m.ID] {
				seen[m.ID] = true
				p := m.post(SourceOAuth)
				p.NoCaption = noCaptions
				posts = append(posts, p)
			}
		}
		if len(posts) >= limit || len(pg.Data) == 0 || pg.Paging.Next == "" {
			break
		}
		next := pg.Paging.Next
		pg = igPage{}
		if err := getJSON(ctx, "instagram", next, &pg); err != nil {
			break // keep what we have
		}
	}
	return posts, noCaptions, nil
}

// Media insight metrics per kind (Instagram Login, lifetime). Metrics that
// Instagram refuses for an account are dropped for the rest of the fetch.
var igMetrics = map[string][]string{
	KindReel:     {"views", "reach", "likes", "comments", "shares", "saved", "total_interactions", "ig_reels_avg_watch_time", "ig_reels_video_view_total_time"},
	KindVideo:    {"views", "reach", "likes", "comments", "shares", "saved", "total_interactions"},
	KindImage:    {"views", "reach", "likes", "comments", "shares", "saved", "total_interactions"},
	KindCarousel: {"views", "reach", "likes", "comments", "shares", "saved", "total_interactions"},
}

type igInsight struct {
	Name   string `json:"name"`
	Values []struct {
		Value json.Number `json:"value"`
	} `json:"values"`
	TotalValue *struct {
		Value json.Number `json:"value"`
	} `json:"total_value"`
}

func (m igInsight) value() float64 {
	var n json.Number
	if m.TotalValue != nil {
		n = m.TotalValue.Value
	} else if len(m.Values) > 0 {
		n = m.Values[len(m.Values)-1].Value
	}
	f, _ := n.Float64()
	return f
}

// mediaInsights fetches the insights of one post. All metrics are asked in
// one call; when Instagram rejects the set (error 100: a metric does not
// apply) they are asked one by one and the refused ones are remembered in bad.
func mediaInsights(ctx context.Context, tok *IGToken, p *Post, bad *badMetrics) error {
	metrics := bad.filter(p.Kind, igMetrics[p.Kind])
	if len(metrics) == 0 {
		return nil
	}
	fetch := func(ms []string) ([]igInsight, error) {
		var res struct {
			Data []igInsight `json:"data"`
		}
		err := getJSON(ctx, "instagram", igURL(p.ID+"/insights", url.Values{"metric": {strings.Join(ms, ",")}, "access_token": {tok.AccessToken}}), &res)
		return res.Data, err
	}
	data, err := fetch(metrics)
	if err != nil {
		if errors.Is(err, ErrUnauthorized) || metaCode(err) != 100 {
			return err
		}
		data = nil
		for _, m := range metrics {
			d, err := fetch([]string{m})
			if err != nil {
				if errors.Is(err, ErrUnauthorized) {
					return err
				}
				bad.add(p.Kind, m)
				continue
			}
			data = append(data, d...)
		}
	}
	applyInsights(p, data)
	return nil
}

func applyInsights(p *Post, data []igInsight) {
	if len(data) == 0 {
		return
	}
	p.HasInsights = true
	for _, m := range data {
		v := m.value()
		switch m.Name {
		case "views":
			p.Views = int64(v)
		case "reach":
			p.Reach = int64(v)
		case "likes":
			p.Likes, p.HasCounts = int64(v), true
		case "comments":
			p.Comments, p.HasCounts = int64(v), true
		case "shares":
			p.Shares = int64(v)
		case "saved":
			p.Saves = int64(v)
		case "ig_reels_avg_watch_time": // milliseconds
			p.AvgWatchSec = v / 1000
		case "ig_reels_video_view_total_time": // milliseconds
			p.TotalWatchSec = v / 1000
		}
	}
}

type badMetrics struct {
	mu sync.Mutex
	m  map[string]map[string]bool
}

func (b *badMetrics) add(kind, metric string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.m == nil {
		b.m = map[string]map[string]bool{}
	}
	if b.m[kind] == nil {
		b.m[kind] = map[string]bool{}
	}
	b.m[kind][metric] = true
}

func (b *badMetrics) filter(kind string, ms []string) []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	var out []string
	for _, m := range ms {
		if !b.m[kind][m] {
			out = append(out, m)
		}
	}
	return out
}

func (b *badMetrics) list() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	var out []string
	for k, ms := range b.m {
		for m := range ms {
			out = append(out, k+"."+m)
		}
	}
	return out
}

// IGAccountInsights reads account totals of the last `days` days (max 30).
func IGAccountInsights(ctx context.Context, tok *IGToken, igID string, days int, now time.Time) (*AccountInsights, error) {
	if days <= 0 || days > 30 {
		days = 28
	}
	if igID == "" {
		igID = "me"
	}
	until := now.UTC().Truncate(24 * time.Hour)
	since := until.AddDate(0, 0, -days)
	q := url.Values{"metric": {"reach,views,accounts_engaged,total_interactions"}, "period": {"day"}, "metric_type": {"total_value"},
		"since": {strconv.FormatInt(since.Unix(), 10)}, "until": {strconv.FormatInt(until.Unix(), 10)}, "access_token": {tok.AccessToken}}
	var res struct {
		Data []igInsight `json:"data"`
	}
	if err := getJSON(ctx, "instagram", igURL(igID+"/insights", q), &res); err != nil {
		return nil, err
	}
	ai := &AccountInsights{Days: days, Since: since, Until: until}
	for _, m := range res.Data {
		v := int64(m.value())
		switch m.Name {
		case "reach":
			ai.Reach = v
		case "views":
			ai.Views = v
		case "accounts_engaged":
			ai.AccountsEngaged = v
		case "total_interactions":
			ai.TotalInteractions = v
		}
	}
	return ai, nil
}

// FetchInstagram reads everything of a connected account: profile, the
// latest `limit` posts with their insights, cover sizes and the account
// insights of the last 28 days. Insight errors are warnings, not failures.
func FetchInstagram(ctx context.Context, tok *IGToken, limit int, progress func(done, total int)) (*Fetched, error) {
	acc, err := IGProfile(ctx, tok)
	if err != nil {
		return nil, err
	}
	if !tok.ExpiresAt.IsZero() {
		exp := tok.ExpiresAt
		acc.TokenExpiresAt = &exp
	}
	posts, noCaptions, err := IGMedia(ctx, tok, limit)
	if err != nil {
		return nil, err
	}
	f := &Fetched{Account: acc, Posts: posts, NoCaptions: noCaptions}
	if noCaptions {
		f.Warnings = append(f.Warnings, "Instagram Login did not return captions; they come from Business Discovery or a data export")
	}
	var bad badMetrics
	var wg sync.WaitGroup
	var mu sync.Mutex
	var authErr error
	sem := make(chan struct{}, 4)
	done := 0
	for i := range f.Posts {
		p := &f.Posts[i]
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if ctx.Err() != nil {
				return
			}
			if p.Kind != KindStory {
				if err := mediaInsights(ctx, tok, p, &bad); err != nil {
					mu.Lock()
					if errors.Is(err, ErrUnauthorized) {
						authErr = err
					} else if len(f.Warnings) < 5 {
						f.Warnings = append(f.Warnings, "insights of "+p.ID+": "+err.Error())
					}
					mu.Unlock()
				}
			}
			if p.Width == 0 && p.CoverURL != "" {
				if w, h := probeSize(ctx, p.CoverURL); w > 0 {
					p.Width, p.Height, p.SizeFromCover = w, h, true
				}
			}
			mu.Lock()
			done++
			n := done
			mu.Unlock()
			if progress != nil {
				progress(n, len(f.Posts))
			}
		}()
	}
	wg.Wait()
	if authErr != nil {
		return nil, authErr
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if l := bad.list(); len(l) > 0 {
		f.Warnings = append(f.Warnings, "Instagram did not provide: "+strings.Join(l, ", "))
	}
	if ai, err := IGAccountInsights(ctx, tok, acc.PlatformID, 28, time.Now()); err == nil {
		f.Account.Insights = ai
	} else if errors.Is(err, ErrUnauthorized) {
		return nil, err
	} else {
		f.Warnings = append(f.Warnings, "account insights: "+err.Error())
	}
	return f, nil
}
