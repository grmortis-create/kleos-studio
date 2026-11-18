package api

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"kleos/internal/model"
	"kleos/internal/store"
	"kleos/internal/youtube"
)

// Creator invites: the agency sends a link; the channel owner signs in with
// Google on their own phone or PC; the public connect page (GitHub Pages)
// shows a code; the owner sends it back and the agency pastes it here.

const inviteTTL = 14 * 24 * time.Hour

type inviteReq struct {
	CreatorID int64  `json:"creatorId"`
	Lang      string `json:"lang"` // el | en
}

type inviteOut struct {
	Invite  model.YouTubeInvite `json:"invite"`
	Link    string              `json:"link"`    // what the agency sends
	Message string              `json:"message"` // ready-to-send text with the link
}

// inviteApp is the OAuth client of invites: same client, the public page as
// redirect.
func (s *Server) inviteApp(r *http.Request, redirect string) (youtube.OAuthApp, error) {
	app, err := s.oauthApp(r)
	if err != nil {
		return app, err
	}
	app.RedirectURL = redirect
	return app, nil
}

// POST /api/youtube/invites
func (s *Server) createInvite(w http.ResponseWriter, r *http.Request) {
	var in inviteReq
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	redirect := s.Settings.Get().YouTubeInviteURL
	app, err := s.inviteApp(r, redirect)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "%v", err)
		return
	}
	lang := "el"
	if in.Lang == "en" {
		lang = "en"
	}
	b := make([]byte, 18)
	_, _ = rand.Read(b)
	now := time.Now().UTC()
	inv := model.YouTubeInvite{ID: base64.RawURLEncoding.EncodeToString(b), CreatorID: in.CreatorID, Lang: lang,
		CreatedBy: userName(r), CreatedAt: now, ExpiresAt: now.Add(inviteTTL), RedirectURL: redirect}
	if in.CreatorID > 0 {
		if c, err := s.Store.GetCreator(r.Context(), in.CreatorID); err == nil {
			inv.CreatorName = c.Title
		}
	}
	verifier, challenge := youtube.NewPKCE()
	if err := s.Store.SaveYouTubeInvite(r.Context(), &inv, verifier); err != nil {
		fail(w, err)
		return
	}
	s.activity(r, "publish.invite", "Created a channel invite"+forCreator(inv.CreatorName), inv.CreatorID, "")
	ok(w, inviteOutput(inv, app.ClientID, challenge, redirect))
}

func forCreator(name string) string {
	if name == "" {
		return ""
	}
	return " for " + name
}

// inviteOutput builds the short invite link: the connect page makes the
// Google sign-in address itself (the same one as youtube.InviteAuthURL) from
// the client ID, the state, the PKCE challenge and the scopes (y = force-ssl,
// a = analytics, r = readonly). The fragment never reaches the web server of
// the page.
func inviteOutput(inv model.YouTubeInvite, clientID, challenge, page string) inviteOut {
	frag := url.Values{}
	frag.Set("c", clientID)
	frag.Set("s", inv.ID)
	frag.Set("p", challenge)
	frag.Set("sc", "yar")
	frag.Set("l", inv.Lang)
	if inv.CreatorName != "" {
		frag.Set("n", inv.CreatorName)
	}
	link := page + "#" + frag.Encode()
	return inviteOut{Invite: inv, Link: link, Message: inviteMessage(inv.Lang, inv.CreatorName, link)}
}

func inviteMessage(lang, name, link string) string {
	// Google shows the channels of an account in one list. A Brand Account can show
	// the name of its owner, not the name of the channel, so the message says what to look for.
	pickEN := "3. If Google shows the list \"Choose an account or a brand account\", click the one of the channel that you want to connect"
	pickEL := "3. Αν η Google δείξει τη λίστα «Επιλογή λογαριασμού ή λογαριασμού επωνυμίας», πάτα εκείνον του καναλιού που θέλεις να συνδέσεις"
	if name != "" {
		pickEN += " (" + name + "). The name in the list can be the name of the owner, not of the channel"
		pickEL += " (" + name + "). Το όνομα στη λίστα μπορεί να είναι του ιδιοκτήτη και όχι του καναλιού"
	}
	pickEN += ".\n"
	pickEL += ".\n"
	if lang == "en" {
		hello := "Hi!"
		if name != "" {
			hello = "Hi " + name + "!"
		}
		return hello + "\n" +
			"To improve your videos (titles, thumbnails, descriptions) and see the real statistics, please connect your channel to ViewForge. It takes 1 minute:\n\n" +
			"1. Open this link: " + link + "\n" +
			"2. Click \"Continue with Google\" and sign in with the account of the channel.\n" +
			pickEN +
			"4. If you see \"Google hasn't verified this app\", click \"Advanced\", then \"Go to ... (unsafe)\" or \"Continue\".\n" +
			"5. Click \"Select all\", then \"Continue\".\n" +
			"6. Send me the code that you see, right away.\n\n" +
			"We never delete videos or comments, and every change is reviewed first."
	}
	hello := "Γεια σου!"
	if name != "" {
		hello = "Γεια σου " + name + "!"
	}
	return hello + "\n" +
		"Για να βελτιώνουμε τα βίντεό σου (τίτλους, μικρογραφίες, περιγραφές) και να βλέπουμε τα πραγματικά στατιστικά, σύνδεσε το κανάλι σου με το ViewForge. Θέλει 1 λεπτό:\n\n" +
		"1. Άνοιξε αυτό το link: " + link + "\n" +
		"2. Πάτα «Συνέχεια με Google» και συνδέσου με τον λογαριασμό του καναλιού.\n" +
		pickEL +
		"4. Αν δεις «Η Google δεν έχει επαληθεύσει αυτή την εφαρμογή», πάτα «Για προχωρημένους» και μετά «Συνέχεια» (ή «Μετάβαση στο ...»).\n" +
		"5. Πάτα «Επιλογή όλων» και μετά «Συνέχεια».\n" +
		"6. Στείλε μου αμέσως τον κωδικό που θα εμφανιστεί.\n\n" +
		"Δεν διαγράφουμε ποτέ βίντεο ή σχόλια, και κάθε αλλαγή γίνεται μόνο μετά από έλεγχο."
}

// GET /api/youtube/invites
// inviteRow is an invite in the list. An open invite has its link and its
// ready message, so that the agency can copy them again at any time.
type inviteRow struct {
	model.YouTubeInvite
	Link    string `json:"link,omitempty"`
	Message string `json:"message,omitempty"`
}

func (s *Server) ytInvites(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListYouTubeInvites(r.Context(), 30)
	if err != nil {
		fail(w, err)
		return
	}
	now := time.Now()
	out := make([]inviteRow, 0, len(list))
	for _, inv := range list {
		row := inviteRow{YouTubeInvite: inv}
		if inv.UsedAt == nil && now.Before(inv.ExpiresAt) && inv.RedirectURL != "" {
			if app, err := s.inviteApp(r, inv.RedirectURL); err == nil {
				if _, verifier, err := s.Store.GetYouTubeInvite(r.Context(), inv.ID); err == nil && verifier != "" {
					o := inviteOutput(inv, app.ClientID, youtube.PKCEChallenge(verifier), inv.RedirectURL)
					row.Link, row.Message = o.Link, o.Message
				}
			}
		}
		out = append(out, row)
	}
	ok(w, out)
}

// DELETE /api/youtube/invites/{id}
func (s *Server) deleteInvite(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.DeleteYouTubeInvite(r.Context(), r.PathValue("id")); err != nil {
		fail(w, err)
		return
	}
	ok(w, map[string]any{"ok": true})
}

// POST /api/youtube/invites/complete {code}: the code the owner sent back.
func (s *Server) completeInvite(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code string `json:"code"`
	}
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	state, code, okCode := youtube.ParseInviteCode(in.Code)
	if !okCode {
		writeErr(w, http.StatusBadRequest, "paste the whole code that the creator sent (it has a dot in the middle)")
		return
	}
	inv, verifier, err := s.Store.GetYouTubeInvite(r.Context(), state)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "this code does not belong to an invite of this studio - was the invite made on another PC, or cancelled?")
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	if time.Now().After(inv.ExpiresAt) {
		writeErr(w, http.StatusBadRequest, "this invite expired - make a new invite")
		return
	}
	// Google needs the same redirect as in the invite link.
	app, err := s.inviteApp(r, firstNonEmpty(inv.RedirectURL, s.Settings.Get().YouTubeInviteURL))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "%v", err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	tok, err := app.ExchangePKCE(ctx, code, verifier)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "%s", inviteExchangeError(err, app.RedirectURL))
		return
	}
	acc, err := s.saveChannel(ctx, tok, userName(r))
	if err != nil {
		writeErr(w, http.StatusBadGateway, "%v", err)
		return
	}
	now := time.Now().UTC()
	inv.UsedAt, inv.ChannelID, inv.ChannelName = &now, acc.ChannelID, acc.ChannelName
	_ = s.Store.SaveYouTubeInvite(ctx, inv, "")
	ok(w, map[string]any{"account": acc, "invite": inv, "allScopes": acc.Analytics && strings.Contains(tok.Scope, "youtube.force-ssl")})
}

// inviteExchangeError turns Google's answer into the fix the agency needs.
func inviteExchangeError(err error, redirect string) string {
	msg := err.Error()
	switch {
	case strings.Contains(msg, "invalid_client") || strings.Contains(msg, "unauthorized_client"):
		return "Google does not accept the OAuth client of this studio: check the client ID and secret in Settings → Publishing (" + msg + ")"
	case strings.Contains(msg, "redirect_uri_mismatch"):
		return "add " + redirect + " to the authorized redirect URIs of your Google OAuth client, then ask the creator to open the invite link again"
	case strings.Contains(msg, "invalid_grant") || errors.Is(err, youtube.ErrUnauthorized):
		return "the code expired or was already used - ask the creator to open the same invite link again and send the new code"
	}
	return "Google did not accept the code: " + msg
}

// saveChannel stores the token of a newly connected channel (sign-in on this
// PC or an invite) and starts the first analytics sync.
func (s *Server) saveChannel(ctx context.Context, tok *youtube.Token, user string) (*model.YouTubeAccount, error) {
	chID, title, err := youtube.MyChannel(ctx, tok)
	if err != nil {
		return nil, err
	}
	tj, _ := json.Marshal(tok)
	acc := &model.YouTubeAccount{ChannelID: chID, ChannelName: title, Scopes: tok.Scope, Analytics: youtube.HasAnalyticsScope(tok.Scope)}
	if old, err := s.Store.GetYouTubeAccount(ctx, chID); err == nil {
		// Keep the sync state of a reconnected channel.
		acc.ReachJobID, acc.ReachReportedAt, acc.SyncedAt, acc.SyncedThrough = old.ReachJobID, old.ReachReportedAt, old.SyncedAt, old.SyncedThrough
	}
	if err := s.Store.SaveYouTubeAccount(ctx, acc, string(tj)); err != nil {
		return nil, err
	}
	s.activityAs(user, "publish.connected", "Connected YouTube channel "+title+" for publishing and analytics", 0, "")
	if acc.Analytics {
		s.StartAnalyticsSync(chID, title, user)
	}
	return acc, nil
}
