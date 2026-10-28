package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"kleos/internal/ai"
	"kleos/internal/jobs"
	"kleos/internal/model"
	"kleos/internal/scoring"
	"kleos/internal/social"
	"kleos/internal/store"
)

// Instagram + TikTok (internal/social): connect (OAuth), look up (Business
// Discovery), import (data exports), enter manually, score and rewrite.

var (
	socialFlows    = social.NewFlows()
	socialStateKey = []byte(social.RandomToken(32)) // per process: a sign-in never outlives a restart
	socialRefresh  sync.Map                         // "creator/platform" -> token refresh in progress
)

const (
	jobSocial       = "social"
	socialPostLimit = 50        // posts read per refresh
	socialImportMax = 200 << 20 // largest export upload
	platFacebook    = "facebook"
)

func socialPlatform(r *http.Request) (string, error) {
	p := strings.ToLower(strings.TrimSpace(r.PathValue("platform")))
	if !social.ValidPlatform(p) {
		return "", fmt.Errorf("unknown platform %q (instagram or tiktok)", p)
	}
	return p, nil
}

func platformLabel(p string) string {
	switch p {
	case social.TikTok:
		return "TikTok"
	case platFacebook:
		return "Facebook"
	}
	return "Instagram"
}

func requestBase(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

// socialRedirect returns the redirect_uri for the consent dialog and the
// studio's own callback. Meta (Instagram, Facebook) needs HTTPS redirect URIs:
// when the studio runs on plain http and a relay page is set, the dialog
// redirects to the relay, which forwards to the local callback carried in the
// signed state. TikTok's desktop flow accepts the loopback callback itself.
func (s *Server) socialRedirect(r *http.Request, platform string) (redirectURI, local string, relay bool) {
	local = requestBase(r) + "/api/social/oauth/" + platform + "/callback"
	if platform == social.TikTok {
		return local, local, false
	}
	if u := s.Settings.Get().SocialRedirectURL; u != "" && strings.HasPrefix(local, "http://") {
		return u, local, true
	}
	return local, local, false
}

func (s *Server) igApp(redirect string) social.IGApp {
	set := s.Settings.Get()
	return social.IGApp{AppID: set.InstagramAppID, AppSecret: set.InstagramAppSecret, RedirectURI: redirect}
}

func (s *Server) fbApp(redirect string) social.FBApp {
	set := s.Settings.Get()
	return social.FBApp{AppID: set.FacebookAppID, AppSecret: set.FacebookAppSecret, RedirectURI: redirect}
}

func (s *Server) ttApp(redirect string) social.TTApp {
	set := s.Settings.Get()
	return social.TTApp{ClientKey: set.TikTokClientKey, ClientSecret: set.TikTokClientSecret, RedirectURI: redirect}
}

// ---------------------------------------------------------------------------
// status & methodology
// ---------------------------------------------------------------------------

type socialAppStatus struct {
	Configured  bool   `json:"configured"`
	RedirectURI string `json:"redirectUri"` // register exactly this in the developer app
	Callback    string `json:"callback"`    // the studio's own callback (the relay forwards here)
	ViaRelay    bool   `json:"viaRelay"`
	Note        string `json:"note,omitempty"`
}

func (s *Server) socialStatusData(r *http.Request) map[string]any {
	set := s.Settings.Get()
	app := func(platform string, configured bool) socialAppStatus {
		redirect, local, relay := s.socialRedirect(r, platform)
		st := socialAppStatus{Configured: configured, RedirectURI: redirect, Callback: local, ViaRelay: relay}
		switch {
		case platform == social.TikTok && !social.LoopbackReturn(local):
			st.Note = "TikTok's desktop sign-in only returns to 127.0.0.1 or localhost: open the studio on its own computer to connect."
		case platform != social.TikTok && !relay && strings.HasPrefix(local, "http://"):
			st.Note = "Meta asks for an HTTPS redirect URI. Without an OAuth relay page this plain-http callback may be refused; set up the relay (docs/SOCIAL.md)."
		}
		return st
	}
	fb := map[string]any{"app": app(platFacebook, set.FacebookAppID != "" && set.FacebookAppSecret != ""), "connected": false}
	if d, err := s.Store.DiscoveryAccount(); err == nil {
		fb["connected"] = true
		fb["account"] = map[string]any{"igUsername": d.IGUsername, "igUserId": d.IGUserID, "pageName": d.PageName,
			"connectedAt": d.ConnectedAt, "expiresAt": d.ExpiresAt}
	}
	return map[string]any{
		"instagram": app(social.Instagram, set.InstagramAppID != "" && set.InstagramAppSecret != ""),
		"tiktok":    app(social.TikTok, set.TikTokClientKey != "" && set.TikTokClientSecret != ""),
		"discovery": fb,
		"relayUrl":  set.SocialRedirectURL,
		"limits": map[string]any{
			"instagram": map[string]int{"bio": social.IGBioMax, "caption": social.IGCaptionMax, "hashtags": social.IGHashtagMax, "links": social.IGLinksMax},
			"tiktok":    map[string]int{"bio": social.TTBioMax, "caption": social.TTCaptionAPI, "captionApp": social.TTCaptionApp, "hashtags": social.TTHashtagMax, "nickname": social.TTNicknameMax},
		},
		"importMaxBytes": socialImportMax,
	}
}

func (s *Server) socialStatus(w http.ResponseWriter, r *http.Request) { ok(w, s.socialStatusData(r)) }

func (s *Server) socialMethodology(w http.ResponseWriter, r *http.Request) {
	ok(w, map[string]any{"rules": social.Methodology(), "weights": social.Weights, "elements": social.Elements, "version": social.Version})
}

// ---------------------------------------------------------------------------
// read
// ---------------------------------------------------------------------------

type socialPlatformView struct {
	Account *social.Account `json:"account"`
	Posts   []social.Post   `json:"posts"`
	Report  *social.Report  `json:"report"`
}

// socialContext: the creator's YouTube topics and the other platform's account.
func (s *Server) socialContext(ctx context.Context, c *model.Creator, accounts map[string]*social.Account) *social.Context {
	var topics []string
	for i, k := range c.Keywords {
		if i >= 15 {
			break
		}
		topics = append(topics, k)
	}
	if c.Category != "" {
		topics = append(topics, c.Category)
	}
	if vs, err := s.Store.ListVideos(ctx, store.VideoFilter{CreatorID: c.ID, Limit: 60}); err == nil {
		for _, k := range scoring.Keywords(vs, 12) {
			topics = append(topics, k.Term)
		}
	}
	return &social.Context{Creator: c, Topics: topics, Others: accounts, Now: time.Now()}
}

func (s *Server) socialPayload(r *http.Request, c *model.Creator) (map[string]any, error) {
	ctx := r.Context()
	accs, err := s.Store.SocialAccounts(ctx, c.ID)
	if err != nil {
		return nil, err
	}
	byP := map[string]*social.Account{}
	for i := range accs {
		byP[accs[i].Platform] = &accs[i]
	}
	sctx := s.socialContext(ctx, c, byP)
	out := map[string]socialPlatformView{}
	for _, p := range []string{social.Instagram, social.TikTok} {
		v := socialPlatformView{Posts: []social.Post{}}
		if a := byP[p]; a != nil {
			posts, err := s.Store.SocialPosts(ctx, c.ID, p, 100)
			if err != nil {
				return nil, err
			}
			rep := social.Score(a, posts, sctx)
			v.Account, v.Posts, v.Report = a, posts, &rep
			if a.Connected {
				s.keepTokenFresh(c.ID, p)
			}
		}
		out[p] = v
	}
	return map[string]any{"creatorId": c.ID, "platforms": out, "status": s.socialStatusData(r)}, nil
}

func (s *Server) socialCreator(r *http.Request) (*model.Creator, error) {
	id, err := pathInt(r, "id")
	if err != nil {
		return nil, err
	}
	return s.Store.GetCreator(r.Context(), id)
}

func (s *Server) creatorSocial(w http.ResponseWriter, r *http.Request) {
	c, err := s.socialCreator(r)
	if err != nil {
		fail(w, err)
		return
	}
	p, err := s.socialPayload(r, c)
	if err != nil {
		fail(w, err)
		return
	}
	ok(w, p)
}

// ---------------------------------------------------------------------------
// OAuth: Instagram Login, TikTok Login Kit, Facebook Login (agency)
// ---------------------------------------------------------------------------

// safeBack accepts only same-site paths ("/creators/1?tab=social").
func safeBack(back, def string) string {
	if back == "" || !strings.HasPrefix(back, "/") || strings.HasPrefix(back, "//") || strings.ContainsAny(back, "\\\r\n") {
		return def
	}
	return back
}

func defaultBack(platform string, creatorID int64) string {
	if platform == platFacebook || creatorID == 0 {
		return "/settings?tab=social"
	}
	return fmt.Sprintf("/creators/%d?tab=social&platform=%s", creatorID, platform)
}

func withParam(back, k, v string) string {
	u, err := url.Parse(back)
	if err != nil {
		return back
	}
	q := u.Query()
	q.Set(k, v)
	u.RawQuery = q.Encode()
	return u.String()
}

func (s *Server) socialOAuthStart(w http.ResponseWriter, r *http.Request) {
	platform := strings.ToLower(r.PathValue("platform"))
	q := r.URL.Query()
	creatorID, _ := strconv.ParseInt(q.Get("creatorId"), 10, 64)
	back := safeBack(q.Get("back"), defaultBack(platform, creatorID))
	bail := func(msg string) { http.Redirect(w, r, withParam(back, "error", msg), http.StatusFound) }
	if platform != social.Instagram && platform != social.TikTok && platform != platFacebook {
		writeErr(w, http.StatusNotFound, "unknown platform %q", platform)
		return
	}
	if platform == platFacebook && !roleAllows(userOf(r).Role, admin) {
		bail("only admins can connect the agency's look-up account")
		return
	}
	if platform != platFacebook {
		if creatorID == 0 {
			bail("open the creator first, then connect")
			return
		}
		if _, err := s.Store.GetCreator(r.Context(), creatorID); err != nil {
			bail("creator not found")
			return
		}
	}
	redirect, local, _ := s.socialRedirect(r, platform)
	nonce := social.RandomToken(16)
	state := social.SignState(socialStateKey, social.State{Return: local, Nonce: nonce, Platform: platform, CreatorID: creatorID,
		Expires: time.Now().Add(social.FlowTTL).Unix()})
	fl := social.Flow{Platform: platform, CreatorID: creatorID, RedirectURI: redirect, Return: back, User: userName(r)}
	var dest string
	switch platform {
	case social.Instagram:
		app := s.igApp(redirect)
		if app.AppID == "" || app.AppSecret == "" {
			bail("add the Instagram app id and secret in Settings → Social first")
			return
		}
		dest = app.AuthURL(state)
	case social.TikTok:
		if !social.LoopbackReturn(local) {
			bail("TikTok's desktop sign-in only returns to this computer: open the studio at http://127.0.0.1 and try again")
			return
		}
		app := s.ttApp(redirect)
		if app.ClientKey == "" || app.ClientSecret == "" {
			bail("add the TikTok client key and secret in Settings → Social first")
			return
		}
		fl.Verifier = social.NewVerifier()
		dest = app.AuthURL(state, fl.Verifier)
	case platFacebook:
		app := s.fbApp(redirect)
		if app.AppID == "" || app.AppSecret == "" {
			bail("add the Facebook app id and secret in Settings → Social first")
			return
		}
		dest = app.AuthURL(state)
	}
	socialFlows.Put(nonce, fl)
	http.Redirect(w, r, dest, http.StatusFound)
}

func (s *Server) socialOAuthCallback(w http.ResponseWriter, r *http.Request) {
	platform := strings.ToLower(r.PathValue("platform"))
	q := r.URL.Query()
	st, err := social.ParseState(socialStateKey, q.Get("state"), time.Now())
	var fl social.Flow
	found := false
	if err == nil {
		fl, found = socialFlows.Take(st.Nonce)
	}
	if !found || fl.Platform != platform || st.Platform != platform {
		http.Redirect(w, r, withParam(defaultBack(platform, st.CreatorID), "error", social.ErrBadState.Error()), http.StatusFound)
		return
	}
	back := fl.Return
	bail := func(msg string) { http.Redirect(w, r, withParam(back, "error", msg), http.StatusFound) }
	if e := q.Get("error"); e != "" {
		msg := q.Get("error_description")
		if msg == "" {
			msg = q.Get("error_reason")
		}
		if msg == "" {
			msg = e
		}
		bail(platformLabel(platform) + " said: " + trimRunes(msg, 200))
		return
	}
	code := strings.TrimSpace(q.Get("code"))
	if code == "" {
		bail("no authorization code came back - try again")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	var label string
	switch platform {
	case social.Instagram:
		tok, err := s.igApp(fl.RedirectURI).Exchange(ctx, code)
		if err != nil {
			bail(err.Error())
			return
		}
		acc, err := social.IGProfile(ctx, tok)
		if err != nil {
			bail(err.Error())
			return
		}
		if !tok.ExpiresAt.IsZero() {
			exp := tok.ExpiresAt
			acc.TokenExpiresAt = &exp
		}
		if err := s.saveConnected(ctx, fl.CreatorID, acc, tok); err != nil {
			bail(err.Error())
			return
		}
		label = "@" + acc.Handle
	case social.TikTok:
		tok, err := s.ttApp(fl.RedirectURI).Exchange(ctx, code, fl.Verifier)
		if err != nil {
			bail(err.Error())
			return
		}
		acc, err := social.TTUserInfo(ctx, tok)
		if err != nil {
			bail(err.Error())
			return
		}
		if !tok.RefreshExpiresAt.IsZero() {
			exp := tok.RefreshExpiresAt
			acc.TokenExpiresAt = &exp
		}
		if err := s.saveConnected(ctx, fl.CreatorID, acc, tok); err != nil {
			bail(err.Error())
			return
		}
		label = "@" + acc.Handle
	case platFacebook:
		d, err := s.fbApp(fl.RedirectURI).Exchange(ctx, code)
		if err != nil {
			bail(err.Error())
			return
		}
		if err := s.Store.SaveDiscoveryAccount(d); err != nil {
			bail(err.Error())
			return
		}
		s.activityAs(fl.User, "social.discovery", "Connected @"+d.IGUsername+" (Facebook Page "+d.PageName+") for Instagram profile look-ups", 0, "")
		http.Redirect(w, r, withParam(back, "connected", "@"+d.IGUsername), http.StatusFound)
		return
	}
	s.activityAs(fl.User, "social.connected", "Connected "+platformLabel(platform)+" "+label, fl.CreatorID, "")
	s.startSocialRefresh(fl.CreatorID, platform, fl.User)
	http.Redirect(w, r, withParam(back, "connected", label), http.StatusFound)
}

// saveConnected stores a freshly connected account and its token.
func (s *Server) saveConnected(ctx context.Context, creatorID int64, acc social.Account, tok any) error {
	old, err := s.otherHandleReplaced(ctx, creatorID, acc.Platform, acc.Handle)
	if err != nil {
		return err
	}
	acc.CreatorID = creatorID
	merged := social.Merge(old, acc)
	merged.Connected = true
	if err := s.Store.SaveSocialAccount(ctx, &merged); err != nil {
		return err
	}
	b, _ := json.Marshal(tok)
	return s.Store.SetSocialToken(ctx, creatorID, acc.Platform, string(b))
}

// otherHandleReplaced returns the stored account, or nil after deleting it
// when it belongs to a different handle (its posts must not mix).
func (s *Server) otherHandleReplaced(ctx context.Context, creatorID int64, platform, handle string) (*social.Account, error) {
	old, err := s.Store.SocialAccount(ctx, creatorID, platform)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	h := social.NormalizeHandle(handle)
	if h != "" && old.Handle != "" && social.NormalizeHandle(old.Handle) != h {
		if err := s.Store.DeleteSocialAccount(ctx, creatorID, platform); err != nil {
			return nil, err
		}
		return nil, nil
	}
	return old, nil
}

func (s *Server) socialDiscoveryDisconnect(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.DeleteDiscoveryAccount(); err != nil {
		fail(w, err)
		return
	}
	s.activity(r, "social.discovery", "Disconnected the Instagram look-up account", 0, "")
	ok(w, map[string]any{"ok": true})
}

// ---------------------------------------------------------------------------
// fetching and storing
// ---------------------------------------------------------------------------

// storeFetched merges a fetch into the stored account and posts.
func (s *Server) storeFetched(ctx context.Context, creatorID int64, platform string, f *social.Fetched) (*social.Account, error) {
	old, err := s.otherHandleReplaced(ctx, creatorID, platform, f.Account.Handle)
	if err != nil {
		return nil, err
	}
	f.Account.CreatorID, f.Account.Platform = creatorID, platform
	acc := social.Merge(old, f.Account)
	if old != nil {
		acc.Connected = old.Connected
	}
	if len(f.Warnings) > 0 {
		log.Printf("social %s creator %d: %s", platform, creatorID, strings.Join(f.Warnings, "; "))
	}
	if err := s.Store.SaveSocialAccount(ctx, &acc); err != nil {
		return nil, err
	}
	stored, err := s.Store.SocialPosts(ctx, creatorID, platform, 500)
	if err != nil {
		return nil, err
	}
	posts := f.Posts
	if f.Account.Source == social.SourceImport {
		posts = social.MatchImported(stored, posts)
	}
	byID := make(map[string]social.Post, len(stored))
	for _, p := range stored {
		byID[p.ID] = p
	}
	if err := s.Store.SaveSocialPosts(ctx, creatorID, platform, social.MergePosts(byID, posts)); err != nil {
		return nil, err
	}
	s.Hub.Publish(jobs.Event{Type: "social", Data: map[string]any{"creatorId": creatorID, "platform": platform}})
	return &acc, nil
}

func (s *Server) startSocialRefresh(creatorID int64, platform, user string) model.Job {
	title := "Refresh " + platformLabel(platform)
	if c, err := s.Store.GetCreator(context.Background(), creatorID); err == nil {
		title += " · " + trimRunes(c.Title, 40)
	}
	return s.Jobs.Start(jobSocial, title, model.Job{CreatorID: creatorID, CreatedBy: user}, func(ctx context.Context, ctl *jobs.Ctl) (any, error) {
		return s.refreshSocial(ctx, ctl, creatorID, platform)
	})
}

// markExpired clears a token Instagram / TikTok no longer accepts.
func (s *Server) markExpired(ctx context.Context, creatorID int64, platform string, cause error) {
	_ = s.Store.SetSocialToken(ctx, creatorID, platform, "")
	if a, err := s.Store.SocialAccount(ctx, creatorID, platform); err == nil {
		a.Connected, a.LastError = false, "The "+platformLabel(platform)+" connection expired: connect again ("+trimRunes(cause.Error(), 120)+")"
		_ = s.Store.SaveSocialAccount(ctx, a)
	}
}

func (s *Server) refreshSocial(ctx context.Context, ctl *jobs.Ctl, creatorID int64, platform string) (any, error) {
	acc, err := s.Store.SocialAccount(ctx, creatorID, platform)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	raw, terr := s.Store.SocialToken(ctx, creatorID, platform)
	var f *social.Fetched
	source := ""
	switch {
	case terr == nil && platform == social.Instagram:
		var tok social.IGToken
		if err := json.Unmarshal([]byte(raw), &tok); err != nil {
			return nil, err
		}
		ctl.Progress(0.03, "Checking the Instagram token")
		nt, err := social.RefreshIG(ctx, &tok)
		if err != nil {
			if errors.Is(err, social.ErrUnauthorized) {
				s.markExpired(ctx, creatorID, platform, err)
			}
			return nil, err
		}
		if nt.AccessToken != tok.AccessToken {
			b, _ := json.Marshal(nt)
			_ = s.Store.SetSocialToken(ctx, creatorID, platform, string(b))
		}
		ctl.Progress(0.08, "Reading the profile and the latest posts")
		f, err = social.FetchInstagram(ctx, nt, socialPostLimit, func(done, total int) {
			ctl.Progress(0.1+0.75*float64(done)/float64(max(total, 1)), fmt.Sprintf("Insights %d/%d", done, total))
		})
		if err != nil {
			if errors.Is(err, social.ErrUnauthorized) {
				s.markExpired(ctx, creatorID, platform, err)
			}
			return nil, err
		}
		source = "Instagram Login"
		if f.NoCaptions {
			if d, err := s.Store.DiscoveryAccount(); err == nil && f.Account.Handle != "" {
				ctl.Progress(0.87, "Reading captions through Business Discovery")
				if bd, err := social.BusinessDiscovery(ctx, d, f.Account.Handle, socialPostLimit); err == nil {
					caps := map[string]string{}
					for _, p := range bd.Posts {
						caps[p.ID] = p.Caption
					}
					for i := range f.Posts {
						if c, ok := caps[f.Posts[i].ID]; ok {
							f.Posts[i].Caption, f.Posts[i].NoCaption = c, false
						}
					}
				}
			}
		}
	case terr == nil && platform == social.TikTok:
		var tok social.TTToken
		if err := json.Unmarshal([]byte(raw), &tok); err != nil {
			return nil, err
		}
		ctl.Progress(0.05, "Checking the TikTok token")
		nt, err := s.ttApp("").Refresh(ctx, &tok)
		if err != nil {
			if errors.Is(err, social.ErrUnauthorized) {
				s.markExpired(ctx, creatorID, platform, err)
			}
			return nil, err
		}
		if nt.AccessToken != tok.AccessToken {
			b, _ := json.Marshal(nt)
			_ = s.Store.SetSocialToken(ctx, creatorID, platform, string(b))
		}
		ctl.Progress(0.2, "Reading the profile and the latest videos")
		if f, err = social.FetchTikTok(ctx, nt, socialPostLimit); err != nil {
			if errors.Is(err, social.ErrUnauthorized) {
				s.markExpired(ctx, creatorID, platform, err)
			}
			return nil, err
		}
		source = "TikTok Login Kit"
	case platform == social.Instagram && acc != nil && acc.Handle != "":
		d, err := s.Store.DiscoveryAccount()
		if err != nil {
			return nil, errors.New("this account is not connected and no look-up account is set: connect the agency's Instagram in Settings → Social, or ask the creator to connect")
		}
		ctl.Progress(0.2, "Looking up @"+acc.Handle)
		if f, err = social.BusinessDiscovery(ctx, d, acc.Handle, 25); err != nil {
			return nil, err
		}
		ctl.Progress(0.6, "Measuring covers")
		social.ProbeCovers(ctx, f.Posts)
		source = "Business Discovery"
	default:
		return nil, errors.New("nothing to refresh: connect the account, look it up (Instagram) or import its data export")
	}
	ctl.Progress(0.92, "Saving")
	saved, err := s.storeFetched(ctx, creatorID, platform, f)
	if err != nil {
		return nil, err
	}
	return map[string]any{"platform": platform, "handle": saved.Handle, "posts": len(f.Posts), "source": source, "warnings": f.Warnings}, nil
}

func (s *Server) socialRefreshHandler(w http.ResponseWriter, r *http.Request) {
	c, err := s.socialCreator(r)
	if err != nil {
		fail(w, err)
		return
	}
	platform, err := socialPlatform(r)
	if err != nil {
		fail(w, err)
		return
	}
	ok(w, s.startSocialRefresh(c.ID, platform, userName(r)))
}

// keepTokenFresh renews an Instagram token in the background when it is
// older than a week (long-lived tokens last 60 days from the last refresh).
func (s *Server) keepTokenFresh(creatorID int64, platform string) {
	if platform != social.Instagram {
		return // TikTok access tokens are refreshed on use
	}
	key := fmt.Sprintf("%d/%s", creatorID, platform)
	if _, busy := socialRefresh.LoadOrStore(key, true); busy {
		return
	}
	go func() {
		defer socialRefresh.Delete(key)
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_, _ = s.refreshIGToken(ctx, creatorID, 7*24*time.Hour)
	}()
}

// refreshIGToken renews a stored Instagram token older than minAge.
func (s *Server) refreshIGToken(ctx context.Context, creatorID int64, minAge time.Duration) (bool, error) {
	raw, err := s.Store.SocialToken(ctx, creatorID, social.Instagram)
	if err != nil {
		return false, err
	}
	var tok social.IGToken
	if err := json.Unmarshal([]byte(raw), &tok); err != nil {
		return false, err
	}
	if time.Since(tok.IssuedAt) < minAge {
		return false, nil
	}
	nt, err := social.RefreshIG(ctx, &tok)
	if err != nil {
		if errors.Is(err, social.ErrUnauthorized) {
			s.markExpired(ctx, creatorID, social.Instagram, err)
		}
		return false, err
	}
	if nt.AccessToken == tok.AccessToken {
		return false, nil
	}
	b, _ := json.Marshal(nt)
	if err := s.Store.SetSocialToken(ctx, creatorID, social.Instagram, string(b)); err != nil {
		return false, err
	}
	if a, err := s.Store.SocialAccount(ctx, creatorID, social.Instagram); err == nil {
		exp := nt.ExpiresAt
		a.TokenExpiresAt = &exp
		_ = s.Store.SaveSocialAccount(ctx, a)
	}
	return true, nil
}

// SocialMaintenance renews the Instagram tokens of every connected creator
// that are older than a week (call it daily; tokens expire after 60 days
// without a refresh). It returns how many tokens were renewed.
func (s *Server) SocialMaintenance(ctx context.Context) int {
	refs, err := s.Store.ConnectedSocialAccounts(ctx)
	if err != nil {
		log.Printf("social maintenance: %v", err)
		return 0
	}
	n := 0
	for _, ref := range refs {
		if ref.Platform != social.Instagram {
			continue
		}
		renewed, err := s.refreshIGToken(ctx, ref.CreatorID, 7*24*time.Hour)
		if err != nil {
			log.Printf("social maintenance: creator %d instagram: %v", ref.CreatorID, err)
		}
		if renewed {
			n++
		}
	}
	return n
}

// ---------------------------------------------------------------------------
// Business Discovery look-up, import, manual entry, disconnect
// ---------------------------------------------------------------------------

func (s *Server) socialDiscover(w http.ResponseWriter, r *http.Request) {
	c, err := s.socialCreator(r)
	if err != nil {
		fail(w, err)
		return
	}
	var in struct {
		Platform string `json:"platform"`
		Handle   string `json:"handle"`
	}
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	if in.Platform == "" {
		in.Platform = social.Instagram
	}
	if in.Platform == social.TikTok {
		writeErr(w, http.StatusBadRequest, "TikTok has no official way to read an account that did not connect: ask the creator to connect TikTok or to send the TikTok data export")
		return
	}
	if in.Platform != social.Instagram {
		writeErr(w, http.StatusBadRequest, "unknown platform %q", in.Platform)
		return
	}
	d, err := s.Store.DiscoveryAccount()
	if err != nil {
		writeErr(w, http.StatusBadRequest, "connect the agency's Instagram professional account (Facebook Login) in Settings → Social first")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	f, err := social.BusinessDiscovery(ctx, d, in.Handle, 25)
	if err != nil {
		fail(w, err)
		return
	}
	pctx, pcancel := context.WithTimeout(ctx, 20*time.Second)
	social.ProbeCovers(pctx, f.Posts)
	pcancel()
	acc, err := s.storeFetched(ctx, c.ID, social.Instagram, f)
	if err != nil {
		fail(w, err)
		return
	}
	s.activity(r, "social.lookup", fmt.Sprintf("Looked up Instagram @%s (%d posts)", acc.Handle, len(f.Posts)), c.ID, "")
	s.socialRespond(w, r, c, map[string]any{"platform": social.Instagram, "posts": len(f.Posts)})
}

func (s *Server) socialRespond(w http.ResponseWriter, r *http.Request, c *model.Creator, extra map[string]any) {
	p, err := s.socialPayload(r, c)
	if err != nil {
		fail(w, err)
		return
	}
	for k, v := range extra {
		p[k] = v
	}
	ok(w, p)
}

func (s *Server) socialImport(w http.ResponseWriter, r *http.Request) {
	c, err := s.socialCreator(r)
	if err != nil {
		fail(w, err)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, socialImportMax+(1<<20))
	platform := strings.ToLower(r.URL.Query().Get("platform"))
	var f *social.Fetched
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
		if err := r.ParseMultipartForm(32 << 20); err != nil {
			writeErr(w, http.StatusBadRequest, "could not read the upload (max 200 MB): %v", err)
			return
		}
		defer r.MultipartForm.RemoveAll()
		file, hdr, err := r.FormFile("file")
		if err != nil {
			writeErr(w, http.StatusBadRequest, "send the export as the form field “file”")
			return
		}
		defer file.Close()
		if p := strings.ToLower(r.FormValue("platform")); p != "" {
			platform = p
		}
		f, err = parseUpload(hdr, file, platform)
		if err != nil {
			fail(w, err)
			return
		}
	} else {
		var in struct {
			Filename string `json:"filename"`
			Data     string `json:"data"` // base64 (a data: URL prefix is accepted)
			Platform string `json:"platform"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid JSON body (or file over 200 MB): %v", err)
			return
		}
		if in.Platform != "" {
			platform = strings.ToLower(in.Platform)
		}
		data := in.Data
		if i := strings.Index(data, ";base64,"); strings.HasPrefix(data, "data:") && i > 0 {
			data = data[i+8:]
		}
		raw, err := base64.StdEncoding.DecodeString(data)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "data is not base64")
			return
		}
		if f, err = social.ParseExport(in.Filename, raw, platform); err != nil {
			fail(w, err)
			return
		}
	}
	if platform != "" && social.ValidPlatform(platform) && f.Account.Platform != platform {
		writeErr(w, http.StatusBadRequest, "this is a %s export, not %s", platformLabel(f.Account.Platform), platformLabel(platform))
		return
	}
	acc, err := s.storeFetched(r.Context(), c.ID, f.Account.Platform, f)
	if err != nil {
		fail(w, err)
		return
	}
	who := ""
	if acc.Handle != "" {
		who = " @" + acc.Handle
	}
	s.activity(r, "social.import", fmt.Sprintf("Imported the %s data export%s (%d posts)", platformLabel(acc.Platform), who, len(f.Posts)), c.ID, "")
	warnings := f.Warnings
	if warnings == nil {
		warnings = []string{}
	}
	s.socialRespond(w, r, c, map[string]any{"platform": acc.Platform, "posts": len(f.Posts), "warnings": warnings})
}

func parseUpload(hdr *multipart.FileHeader, file multipart.File, platform string) (*social.Fetched, error) {
	if hdr.Size > socialImportMax {
		return nil, errors.New("the file is larger than 200 MB")
	}
	if ra, ok := file.(io.ReaderAt); ok {
		return social.ParseExportReader(hdr.Filename, ra, hdr.Size, platform)
	}
	b, err := io.ReadAll(io.LimitReader(file, socialImportMax+1))
	if err != nil {
		return nil, err
	}
	return social.ParseExport(hdr.Filename, b, platform)
}

type socialPostEdit struct {
	ID          string     `json:"id"`
	Caption     *string    `json:"caption"`
	Kind        string     `json:"kind"`
	PostedAt    *time.Time `json:"postedAt"`
	Permalink   *string    `json:"permalink"`
	DurationSec *float64   `json:"durationSec"`
	Likes       *int64     `json:"likes"`
	Comments    *int64     `json:"comments"`
	Views       *int64     `json:"views"`
}

type socialPatchReq struct {
	Handle      *string          `json:"handle"`
	DisplayName *string          `json:"displayName"`
	Bio         *string          `json:"bio"`
	Website     *string          `json:"website"`
	Followers   *int64           `json:"followers"`
	Following   *int64           `json:"following"`
	PostsCount  *int64           `json:"postsCount"`
	AccountType *string          `json:"accountType"`
	HasPhoto    *bool            `json:"hasPhoto"`
	Posts       []socialPostEdit `json:"posts"`
	DeletePosts []string         `json:"deletePosts"`
}

func (s *Server) socialPatch(w http.ResponseWriter, r *http.Request) {
	c, err := s.socialCreator(r)
	if err != nil {
		fail(w, err)
		return
	}
	platform, err := socialPlatform(r)
	if err != nil {
		fail(w, err)
		return
	}
	var in socialPatchReq
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	ctx := r.Context()
	acc, err := s.Store.SocialAccount(ctx, c.ID, platform)
	if errors.Is(err, store.ErrNotFound) {
		acc, err = &social.Account{CreatorID: c.ID, Platform: platform, Source: social.SourceManual, FetchedAt: time.Now().UTC()}, nil
	}
	if err != nil {
		fail(w, err)
		return
	}
	var fields []string
	setS := func(name string, dst *string, v *string, max int) error {
		if v == nil {
			return nil
		}
		t := strings.TrimSpace(*v)
		if max > 0 && social.Runes(t) > max {
			return fmt.Errorf("%s is longer than %d characters", name, max)
		}
		*dst = t
		fields = append(fields, name)
		return nil
	}
	limit := social.BioLimit(platform)
	for _, e := range []error{
		setS("displayName", &acc.DisplayName, in.DisplayName, 64),
		setS("bio", &acc.Bio, in.Bio, limit*2),
		setS("website", &acc.Website, in.Website, 500),
	} {
		if e != nil {
			fail(w, e)
			return
		}
	}
	if in.Handle != nil {
		h := social.NormalizeHandle(*in.Handle)
		if h != "" && acc.Handle != "" && h != social.NormalizeHandle(acc.Handle) && acc.Connected {
			writeErr(w, http.StatusBadRequest, "this account is connected as @%s: disconnect it first to use another handle", acc.Handle)
			return
		}
		acc.Handle, acc.ProfileURL = h, social.ProfileURL(platform, h)
		fields = append(fields, "handle")
	}
	setN := func(name string, dst *int64, v *int64) {
		if v != nil && *v >= 0 {
			*dst = *v
			fields = append(fields, name)
		}
	}
	setN("followers", &acc.Followers, in.Followers)
	setN("following", &acc.Following, in.Following)
	setN("postsCount", &acc.Posts, in.PostsCount)
	if in.AccountType != nil {
		switch t := strings.ToLower(*in.AccountType); t {
		case social.TypeBusiness, social.TypeCreator, social.TypePersonal, "":
			acc.AccountType = t
			fields = append(fields, "accountType")
		default:
			writeErr(w, http.StatusBadRequest, "accountType must be business, creator or personal")
			return
		}
	}
	if in.HasPhoto != nil {
		acc.HasPhoto = *in.HasPhoto
		fields = append(fields, "hasPhoto")
	}
	if acc.Handle == "" {
		writeErr(w, http.StatusBadRequest, "enter the %s username first", platformLabel(platform))
		return
	}
	if acc.Source == "" {
		acc.Source = social.SourceManual
	}
	acc.Manual = append(acc.Manual, fields...)
	if err := s.Store.SaveSocialAccount(ctx, acc); err != nil {
		fail(w, err)
		return
	}
	if len(in.Posts) > 0 {
		var save []social.Post
		for _, e := range in.Posts {
			var p social.Post
			if e.ID != "" {
				old, err := s.Store.SocialPost(ctx, c.ID, platform, e.ID)
				if err != nil {
					fail(w, fmt.Errorf("post %s: %w", e.ID, err))
					return
				}
				p = *old
			} else {
				p = social.Post{ID: "m" + social.RandomToken(6), Platform: platform, Kind: social.KindReel, Source: social.SourceManual, PostedAt: time.Now().UTC()}
				if platform == social.TikTok {
					p.Kind = social.KindVideo
				}
			}
			if e.Caption != nil {
				if social.Runes(*e.Caption) > social.TTCaptionApp {
					fail(w, errors.New("the caption is longer than 4,000 characters"))
					return
				}
				p.Caption, p.NoCaption = *e.Caption, false
			}
			switch e.Kind {
			case "":
			case social.KindReel, social.KindVideo, social.KindCarousel, social.KindImage:
				p.Kind = e.Kind
			default:
				writeErr(w, http.StatusBadRequest, "kind must be reel, video, carousel or image")
				return
			}
			if e.PostedAt != nil {
				p.PostedAt = e.PostedAt.UTC()
			}
			if e.Permalink != nil {
				p.Permalink = strings.TrimSpace(*e.Permalink)
			}
			if e.DurationSec != nil && *e.DurationSec >= 0 {
				p.DurationSec = *e.DurationSec
			}
			if e.Likes != nil || e.Comments != nil || e.Views != nil {
				if e.Likes != nil {
					p.Likes = max(*e.Likes, 0)
				}
				if e.Comments != nil {
					p.Comments = max(*e.Comments, 0)
				}
				if e.Views != nil {
					p.Views = max(*e.Views, 0)
				}
				p.HasCounts = true
			}
			save = append(save, p)
		}
		if err := s.Store.SaveSocialPosts(ctx, c.ID, platform, save); err != nil {
			fail(w, err)
			return
		}
	}
	if len(in.DeletePosts) > 0 {
		if err := s.Store.DeleteSocialPosts(ctx, c.ID, platform, in.DeletePosts); err != nil {
			fail(w, err)
			return
		}
	}
	s.activity(r, "social.edit", fmt.Sprintf("Edited %s @%s by hand", platformLabel(platform), acc.Handle), c.ID, "")
	s.socialRespond(w, r, c, nil)
}

func (s *Server) socialDisconnect(w http.ResponseWriter, r *http.Request) {
	c, err := s.socialCreator(r)
	if err != nil {
		fail(w, err)
		return
	}
	platform, err := socialPlatform(r)
	if err != nil {
		fail(w, err)
		return
	}
	ctx := r.Context()
	if raw, err := s.Store.SocialToken(ctx, c.ID, platform); err == nil && platform == social.TikTok {
		var tok social.TTToken
		if json.Unmarshal([]byte(raw), &tok) == nil {
			rctx, cancel := context.WithTimeout(ctx, 15*time.Second)
			_ = s.ttApp("").Revoke(rctx, &tok) // best effort
			cancel()
		}
	}
	purge := r.URL.Query().Get("purge") == "1"
	if purge {
		err = s.Store.DeleteSocialAccount(ctx, c.ID, platform)
	} else {
		err = s.Store.SetSocialToken(ctx, c.ID, platform, "")
		if a, gerr := s.Store.SocialAccount(ctx, c.ID, platform); gerr == nil {
			a.Connected, a.TokenExpiresAt = false, nil
			err = errors.Join(err, s.Store.SaveSocialAccount(ctx, a))
		}
	}
	if err != nil {
		fail(w, err)
		return
	}
	verb := "Disconnected"
	if purge {
		verb = "Removed"
	}
	s.activity(r, "social.disconnect", verb+" "+platformLabel(platform)+" of "+c.Title, c.ID, "")
	s.socialRespond(w, r, c, nil)
}

// ---------------------------------------------------------------------------
// AI rewrites (bio, caption), re-scored with the rubric
// ---------------------------------------------------------------------------

// socialTargets: the routing for "social" first, then every ready text model.
func (s *Server) socialTargets(ctx context.Context) []model.AITarget {
	out := s.defaultTargets(ctx, "social")
	seen := map[string]bool{}
	for _, t := range out {
		seen[t.Provider] = true
	}
	for _, p := range s.readyTextProviders(ctx) {
		if !seen[p.ID] && isTextCapable(p) {
			seen[p.ID] = true
			out = append(out, model.AITarget{Provider: p.ID, Model: p.DefaultModel})
		}
	}
	if len(out) > 3 {
		out = out[:3]
	}
	return out
}

func (s *Server) socialRewrite(w http.ResponseWriter, r *http.Request) {
	c, err := s.socialCreator(r)
	if err != nil {
		fail(w, err)
		return
	}
	platform, err := socialPlatform(r)
	if err != nil {
		fail(w, err)
		return
	}
	var in struct {
		Target       string `json:"target"` // bio | caption
		PostID       string `json:"postId"`
		Language     string `json:"language"` // auto | el | en
		Tone         string `json:"tone"`
		Instructions string `json:"instructions"`
		Count        int    `json:"count"`
	}
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	ctx := r.Context()
	acc, err := s.Store.SocialAccount(ctx, c.ID, platform)
	if err != nil {
		fail(w, fmt.Errorf("no %s account yet: %w", platformLabel(platform), err))
		return
	}
	accs, _ := s.Store.SocialAccounts(ctx, c.ID)
	byP := map[string]*social.Account{}
	for i := range accs {
		byP[accs[i].Platform] = &accs[i]
	}
	sctx := s.socialContext(ctx, c, byP)
	posts, _ := s.Store.SocialPosts(ctx, c.ID, platform, 100)
	sctx.Topics = social.Score(acc, posts, sctx).Topics // includes the account's own hashtag topics
	set := s.Settings.Get()
	lang := in.Language
	if lang == "" {
		lang = set.AILanguage
	}
	if in.Tone == "" {
		in.Tone = set.AITone
	}
	rin := social.RewriteInput{Account: acc, Creator: c, Context: sctx, Language: ai.ResolveLanguage(ai.TaskInput{Language: lang, Creator: c}),
		Tone: in.Tone, Instructions: in.Instructions, Count: in.Count}
	var system, prompt string
	switch in.Target {
	case social.TargetBio:
		system, prompt, err = social.BioPrompt(rin)
	case social.TargetCaption:
		p, perr := s.Store.SocialPost(ctx, c.ID, platform, in.PostID)
		if perr != nil {
			fail(w, fmt.Errorf("post %q: %w", in.PostID, perr))
			return
		}
		if p.NoCaption {
			writeErr(w, http.StatusBadRequest, "the caption of this post is unknown - import the data export or enter it by hand first")
			return
		}
		rin.Post = p
		system, prompt, err = social.CaptionPrompt(rin)
	default:
		writeErr(w, http.StatusBadRequest, "target must be bio or caption")
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	targets := s.socialTargets(ctx)
	if len(targets) == 0 {
		writeErr(w, http.StatusBadRequest, "no AI is connected yet - open AI Hub and connect Claude, OpenAI, DeepSeek, Gemini or a CLI")
		return
	}
	user := userName(r)
	what := "bio"
	if in.Target == social.TargetCaption {
		what = "caption"
	}
	title := fmt.Sprintf("AI %s %s · @%s", platformLabel(platform), what, acc.Handle)
	task := "social." + in.Target
	job := s.Jobs.Start(jobSocial, title, model.Job{CreatorID: c.ID, CreatedBy: user}, func(jctx context.Context, ctl *jobs.Ctl) (any, error) {
		var errs []string
		for i, t := range targets {
			ctl.Progress(0.1+0.8*float64(i)/float64(len(targets)), "Asking "+t.Provider)
			resp, err := s.AI.Complete(jctx, ai.Request{Provider: t.Provider, Model: t.Model, System: system, Prompt: prompt,
				JSON: true, MaxTokens: 2500, Task: task, User: user})
			if err == nil {
				out := map[string]any{"target": in.Target, "platform": platform, "postId": in.PostID, "provider": resp.Provider, "model": resp.Model}
				if in.Target == social.TargetBio {
					opts, perr := social.ParseBioAnswer(resp.Text, acc, sctx)
					if perr == nil {
						out["options"], out["scoreBefore"] = opts, opts[0].ScoreBefore
						return out, nil
					}
					err = perr
				} else {
					opts, perr := social.ParseCaptionAnswer(resp.Text, acc, rin.Post, sctx)
					if perr == nil {
						out["options"], out["scoreBefore"] = opts, opts[0].ScoreBefore
						return out, nil
					}
					err = perr
				}
			}
			errs = append(errs, t.Provider+": "+trimRunes(err.Error(), 160))
			if jctx.Err() != nil {
				break
			}
		}
		return nil, fmt.Errorf("no AI answered (%s)", strings.Join(errs, "; "))
	})
	ok(w, job)
}
