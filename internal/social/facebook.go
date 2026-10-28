package social

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// FBScopes are the Facebook Login permissions the agency grants once for
// Business Discovery (its own Instagram professional account linked to a
// Facebook Page).
const FBScopes = "instagram_basic,instagram_manage_insights,pages_show_list,pages_read_engagement"

// FBApp is the agency's Facebook app (Facebook Login for Business Discovery).
type FBApp struct {
	AppID       string
	AppSecret   string
	RedirectURI string
}

// DiscoveryAccount is the agency's own Instagram professional account used to
// look up other public professional accounts.
type DiscoveryAccount struct {
	IGUserID    string     `json:"igUserId"`
	IGUsername  string     `json:"igUsername"`
	PageID      string     `json:"pageId"`
	PageName    string     `json:"pageName"`
	UserToken   string     `json:"userToken,omitempty"` // long-lived user token (60 days)
	PageToken   string     `json:"pageToken,omitempty"` // page token (no expiry when made from a long-lived user token)
	ExpiresAt   *time.Time `json:"expiresAt,omitempty"` // user token expiry
	ConnectedAt time.Time  `json:"connectedAt"`
}

// AuthURL is the Facebook Login dialog.
func (a FBApp) AuthURL(state string) string {
	q := url.Values{
		"client_id":     {a.AppID},
		"redirect_uri":  {a.RedirectURI},
		"response_type": {"code"},
		"scope":         {FBScopes},
		"state":         {state},
	}
	return Hosts.FacebookWWW + "/" + GraphVersion + "/dialog/oauth?" + q.Encode()
}

func fbURL(path string, q url.Values) string {
	return Hosts.FacebookGraph + "/" + GraphVersion + "/" + strings.TrimPrefix(path, "/") + "?" + q.Encode()
}

// Exchange trades the code for a long-lived user token and finds the first
// Facebook Page with a linked Instagram professional account.
func (a FBApp) Exchange(ctx context.Context, code string) (*DiscoveryAccount, error) {
	if a.AppID == "" || a.AppSecret == "" {
		return nil, fmt.Errorf("%w: add the Facebook app id and secret in Settings → Social", ErrNotConfigured)
	}
	var short struct {
		AccessToken string `json:"access_token"`
	}
	err := getJSON(ctx, "facebook", fbURL("oauth/access_token", url.Values{"client_id": {a.AppID}, "client_secret": {a.AppSecret},
		"redirect_uri": {a.RedirectURI}, "code": {strings.TrimSpace(code)}}), &short)
	if err != nil {
		return nil, err
	}
	if short.AccessToken == "" {
		return nil, errors.New("facebook: token answer without access_token")
	}
	var long struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	err = getJSON(ctx, "facebook", fbURL("oauth/access_token", url.Values{"grant_type": {"fb_exchange_token"}, "client_id": {a.AppID},
		"client_secret": {a.AppSecret}, "fb_exchange_token": {short.AccessToken}}), &long)
	if err != nil {
		return nil, err
	}
	d := &DiscoveryAccount{UserToken: long.AccessToken, ConnectedAt: time.Now().UTC()}
	if d.UserToken == "" {
		d.UserToken = short.AccessToken
	}
	if long.ExpiresIn > 0 {
		exp := time.Now().UTC().Add(time.Duration(long.ExpiresIn) * time.Second)
		d.ExpiresAt = &exp
	}
	if err := d.findPage(ctx); err != nil {
		return nil, err
	}
	return d, nil
}

// findPage picks the first Page that has an Instagram professional account.
// The linked account is read with field expansion; pages without it in the
// answer are asked one by one (the documented two-step way).
func (d *DiscoveryAccount) findPage(ctx context.Context) error {
	type igRef struct {
		ID       string `json:"id"`
		Username string `json:"username"`
	}
	type page struct {
		ID          string `json:"id"`
		Name        string `json:"name"`
		AccessToken string `json:"access_token"`
		IG          *igRef `json:"instagram_business_account"`
	}
	var res struct {
		Data []page `json:"data"`
	}
	err := getJSON(ctx, "facebook", fbURL("me/accounts", url.Values{"fields": {"id,name,access_token,instagram_business_account{id,username}"},
		"access_token": {d.UserToken}}), &res)
	if fieldError(err) {
		res.Data = nil
		err = getJSON(ctx, "facebook", fbURL("me/accounts", url.Values{"access_token": {d.UserToken}}), &res)
	}
	if err != nil {
		return err
	}
	for _, p := range res.Data {
		if p.IG == nil {
			var one page
			if getJSON(ctx, "facebook", fbURL(p.ID, url.Values{"fields": {"instagram_business_account{id,username}"}, "access_token": {d.UserToken}}), &one) == nil {
				p.IG = one.IG
			}
		}
		if p.IG != nil && p.IG.ID != "" {
			d.PageID, d.PageName, d.PageToken = p.ID, p.Name, p.AccessToken
			d.IGUserID, d.IGUsername = p.IG.ID, p.IG.Username
			return nil
		}
	}
	return errors.New("facebook: none of your Facebook Pages has a linked Instagram professional account - link one (Instagram app → Settings → Accounts Center, or the Page settings) and connect again")
}

// ErrNoBusinessAccount: Business Discovery only sees public Business or
// Creator accounts.
var ErrNoBusinessAccount = errors.New("Instagram found no public Business or Creator account with this username (personal and private accounts cannot be looked up)")

// Business Discovery field sets, richest first. Meta marks only username,
// biography, website, followers_count, media_count and id as public; the
// others are asked first and dropped when refused.
var (
	bdFieldSets = []string{
		"id,username,name,biography,website,followers_count,follows_count,media_count,profile_picture_url",
		"id,username,biography,website,followers_count,media_count",
	}
	bdMediaFieldSets = []string{
		"id,caption,like_count,comments_count,view_count,media_type,media_product_type,permalink,timestamp,media_url,thumbnail_url",
		"id,caption,like_count,comments_count,media_type,media_product_type,permalink,timestamp",
		"id,caption,like_count,comments_count,media_type,permalink,timestamp",
	}
)

// BusinessDiscovery reads the public profile and the latest posts (up to
// limit, max 50) of another professional Instagram account. It needs the
// agency's Facebook user token (the page token is tried when it fails).
func BusinessDiscovery(ctx context.Context, d *DiscoveryAccount, handle string, limit int) (*Fetched, error) {
	if d == nil || d.IGUserID == "" {
		return nil, errors.New("connect the agency's Instagram account (Facebook Login) in Settings → Social first")
	}
	h := NormalizeHandle(handle)
	if h == "" || strings.ContainsAny(h, " ,(){}") {
		return nil, fmt.Errorf("invalid Instagram username %q", handle)
	}
	if limit <= 0 || limit > 50 {
		limit = 25
	}
	type bdNode struct {
		igProfile
		Media struct {
			Data []igMedia `json:"data"`
		} `json:"media"`
	}
	var res struct {
		BD *bdNode `json:"business_discovery"`
	}
	call := func(token, fields, mediaFields string) error {
		res.BD = nil
		f := "business_discovery.username(" + h + "){" + fields + ",media.limit(" + strconv.Itoa(limit) + "){" + mediaFields + "}}"
		return getJSON(ctx, "instagram", fbURL(d.IGUserID, url.Values{"fields": {f}, "access_token": {token}}), &res)
	}
	var err error
	for _, tok := range []string{d.UserToken, d.PageToken} {
		if tok == "" {
			continue
		}
	sets:
		for _, fs := range bdFieldSets {
			for _, ms := range bdMediaFieldSets {
				err = call(tok, fs, ms)
				if err == nil || !fieldError(err) || notFound(err) {
					break sets
				}
			}
		}
		if err == nil || !errors.Is(err, ErrUnauthorized) {
			break
		}
	}
	if err != nil {
		if notFound(err) {
			return nil, ErrNoBusinessAccount
		}
		return nil, err
	}
	if res.BD == nil {
		return nil, ErrNoBusinessAccount
	}
	p := res.BD
	acc := Account{Platform: Instagram, PlatformID: p.ID, Handle: NormalizeHandle(p.Username), DisplayName: p.Name, Bio: p.Biography,
		Website: p.Website, AvatarURL: p.ProfilePictureURL, ProfileURL: ProfileURL(Instagram, p.Username),
		Followers: p.FollowersCount, Following: p.FollowsCount, Posts: p.MediaCount,
		Source: SourceDiscovery, FetchedAt: time.Now().UTC()}
	if acc.Handle == "" {
		acc.Handle = h
	}
	if acc.ProfileURL == "" {
		acc.ProfileURL = ProfileURL(Instagram, h)
	}
	f := &Fetched{Account: acc}
	for _, m := range p.Media.Data {
		f.Posts = append(f.Posts, m.post(SourceDiscovery))
	}
	return f, nil
}

// notFound: Business Discovery found no professional account by that name.
func notFound(err error) bool {
	var ae *APIError
	if !errors.As(err, &ae) {
		return false
	}
	m := strings.ToLower(ae.Message)
	return ae.Subcode == 2207013 || ae.Code == "110" || strings.Contains(m, "cannot find user") || strings.Contains(m, "invalid user id")
}

// ProbeCovers measures cover sizes of posts that have none (aspect ratio
// for the format rules), 4 at a time.
func ProbeCovers(ctx context.Context, posts []Post) {
	sem := make(chan struct{}, 4)
	done := make(chan struct{})
	n := 0
	for i := range posts {
		p := &posts[i]
		if p.Width > 0 || p.CoverURL == "" {
			continue
		}
		n++
		go func() {
			sem <- struct{}{}
			defer func() { <-sem; done <- struct{}{} }()
			if w, h := probeSize(ctx, p.CoverURL); w > 0 {
				p.Width, p.Height, p.SizeFromCover = w, h, true
			}
		}()
	}
	for ; n > 0; n-- {
		<-done
	}
}
