package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"kleos/internal/cloud"
	"kleos/internal/insights"
	"kleos/internal/model"
	"kleos/internal/store"
	"kleos/internal/youtube"
)

// Private links: the creator app online. The studio encrypts the page of a
// creator and uploads it to the online service, every day and after each
// publish. When the channel's access ends, the online copy goes at once. If
// this PC stays off, the service deletes the copy itself after 7 days.

// linkRefreshAfter: a page is uploaded again after this time, also without new data.
const linkRefreshAfter = 20 * time.Hour

func (s *Server) cloudClient() *cloud.Client {
	set := s.Settings.Get()
	return &cloud.Client{BaseURL: set.CloudURL, Token: set.CloudToken}
}

type linkOut struct {
	Configured  bool       `json:"configured"`
	URL         string     `json:"url,omitempty"`
	PublishedAt *time.Time `json:"publishedAt,omitempty"`
	Error       string     `json:"error,omitempty"`
}

func (s *Server) linkOutOf(l *model.CreatorLink) linkOut {
	c := s.cloudClient()
	out := linkOut{Configured: c.Configured()}
	if l != nil {
		out.URL, out.PublishedAt, out.Error = cloud.URL(c.BaseURL, l.ID, l.Key), l.PublishedAt, l.Error
	}
	return out
}

// creatorCard is the preview of the private link of a creator in Instagram,
// WhatsApp or Messenger: the channel name and its picture (public data: the
// card is not encrypted).
func (s *Server) creatorCard(c *model.Creator) *cloud.Card {
	card := &cloud.Card{Site: s.Settings.Get().AgencyName, Lang: "el",
		Title: c.Title + ": τα στατιστικά του καναλιού σου", Description: "Οι προβολές, τα βίντεο και τι αλλάξαμε, με το πριν και το μετά. Ιδιωτικό link μόνο για σένα."}
	if c.Language == "en" {
		card.Lang, card.Title, card.Description = "en", c.Title+": your channel dashboard", "Views, videos and what we changed, with the before and after. A private link only for you."
	}
	if card.Site == "" {
		card.Site = "ViewForge"
	}
	if strings.HasPrefix(c.AvatarURL, "https://") {
		card.Image = c.AvatarURL
	}
	return card
}

// publishLink makes the page of a creator and uploads it.
func (s *Server) publishLink(ctx context.Context, l *model.CreatorLink, c *model.Creator) error {
	page, err := s.creatorAppPage(ctx, c, "")
	if err == nil {
		err = s.cloudClient().PutPage(ctx, l.ID, l.Key, page, s.creatorCard(c))
	}
	if err != nil {
		l.Error = err.Error()
		_ = s.Store.SaveCreatorLink(context.Background(), l)
		return err
	}
	now := time.Now().UTC()
	l.PublishedAt, l.Error = &now, ""
	return s.Store.SaveCreatorLink(context.Background(), l)
}

// unpublishLink removes the online copy and keeps the link: it works again
// when the creator connects the channel again.
func (s *Server) unpublishLink(ctx context.Context, l *model.CreatorLink, reason string) {
	if err := s.cloudClient().Delete(ctx, l.ID); err != nil {
		log.Printf("private link: delete: %v", err)
		// Try again on the next round: the online copy must go.
		l.Error = reason + " (" + err.Error() + ")"
		_ = s.Store.SaveCreatorLink(context.Background(), l)
		return
	}
	l.PublishedAt, l.Error = nil, reason
	_ = s.Store.SaveCreatorLink(context.Background(), l)
}

// GET /api/links: each connected channel with its own link.
func (s *Server) channelLinks(w http.ResponseWriter, r *http.Request) {
	accs, err := s.Store.ListYouTubeAccounts(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	type row struct {
		linkOut
		CreatorID   int64  `json:"creatorId"`
		Title       string `json:"title"`
		Language    string `json:"language"`
		ChannelName string `json:"channelName"`
	}
	out := []row{}
	for _, a := range accs {
		c, err := s.Store.GetCreatorByChannel(r.Context(), a.ChannelID)
		if err != nil {
			continue
		}
		l, err := s.Store.CreatorLink(r.Context(), c.ID)
		if err != nil {
			fail(w, err)
			return
		}
		out = append(out, row{linkOut: s.linkOutOf(l), CreatorID: c.ID, Title: c.Title, Language: c.Language, ChannelName: a.ChannelName})
	}
	ok(w, out)
}

// GET /api/creators/{id}/link
func (s *Server) creatorLink(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	l, err := s.Store.CreatorLink(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	ok(w, s.linkOutOf(l))
}

// POST /api/creators/{id}/link: makes the link if needed, and uploads the page.
func (s *Server) publishCreatorLink(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	c, err := s.Store.GetCreator(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	if !s.cloudClient().Configured() {
		writeErr(w, http.StatusBadRequest, "%v", cloud.ErrNotConfigured)
		return
	}
	if acc := s.perfAccountOf(r.Context(), c.ChannelID); !acc.Connected || !acc.Analytics {
		writeErr(w, http.StatusBadRequest, "a private link needs the real YouTube data - connect the channel in Settings → Publishing")
		return
	}
	l, err := s.Store.CreatorLink(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	if l == nil {
		pageID, key, err := cloud.NewLink()
		if err != nil {
			fail(w, err)
			return
		}
		l = &model.CreatorLink{CreatorID: id, ID: pageID, Key: key, CreatedAt: time.Now().UTC()}
		if err := s.Store.SaveCreatorLink(r.Context(), l); err != nil {
			fail(w, err)
			return
		}
	}
	if err := s.publishLink(r.Context(), l, c); err != nil {
		writeErr(w, http.StatusBadGateway, "%v", err)
		return
	}
	s.activity(r, "link.published", "Updated the private link of "+c.Title, c.ID, "")
	ok(w, s.linkOutOf(l))
}

// DELETE /api/creators/{id}/link: cancels the link. The old address stops working.
func (s *Server) deleteCreatorLink(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	l, err := s.Store.CreatorLink(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	if l != nil {
		if err := s.cloudClient().Delete(r.Context(), l.ID); err != nil {
			writeErr(w, http.StatusBadGateway, "the online copy is still there: %v", err)
			return
		}
		if err := s.Store.DeleteCreatorLink(r.Context(), id); err != nil {
			fail(w, err)
			return
		}
		s.activity(r, "link.deleted", "Cancelled a private link", id, "")
	}
	ok(w, s.linkOutOf(nil))
}

// POST /api/cloud/check: tests the address and the token of the service.
func (s *Server) cloudCheck(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	if err := s.cloudClient().Check(ctx); err != nil {
		writeErr(w, http.StatusBadGateway, "%v", err)
		return
	}
	ok(w, map[string]any{"ok": true})
}

// setupCodePrefix marks a setup code of the online service.
const setupCodePrefix = "vf1."

type setupCode struct {
	URL   string `json:"u"`
	Token string `json:"t"`
}

// GET /api/cloud/setup-code: the address and the token, for another PC of the
// same agency. Settings do not travel with updates, so a partner pastes this.
func (s *Server) cloudSetupCode(w http.ResponseWriter, r *http.Request) {
	c := s.cloudClient()
	if !c.Configured() {
		writeErr(w, http.StatusBadRequest, "%v", cloud.ErrNotConfigured)
		return
	}
	b, err := json.Marshal(setupCode{URL: c.BaseURL, Token: c.Token})
	if err != nil {
		fail(w, err)
		return
	}
	s.activity(r, "cloud.setup_code", "Copied the setup code of the online service", 0, "")
	ok(w, map[string]string{"code": setupCodePrefix + base64.RawURLEncoding.EncodeToString(b)})
}

// POST /api/cloud/setup {code}: sets up this PC with a code from another PC.
func (s *Server) cloudSetup(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code string `json:"code"`
	}
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	const notCorrect = "this setup code is not correct - copy it again from the other PC"
	raw, found := strings.CutPrefix(strings.TrimSpace(in.Code), setupCodePrefix)
	if !found {
		writeErr(w, http.StatusBadRequest, notCorrect)
		return
	}
	data, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		writeErr(w, http.StatusBadRequest, notCorrect)
		return
	}
	var code setupCode
	if err := json.Unmarshal(data, &code); err != nil || code.URL == "" || code.Token == "" {
		writeErr(w, http.StatusBadRequest, notCorrect)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	if err := (&cloud.Client{BaseURL: code.URL, Token: code.Token}).Check(ctx); err != nil {
		writeErr(w, http.StatusBadGateway, "%v", err)
		return
	}
	if _, err := s.Settings.Update(marshalRaw(map[string]string{"cloudUrl": code.URL, "cloudToken": code.Token})); err != nil {
		fail(w, err)
		return
	}
	s.activity(r, "cloud.setup", "Connected this PC to the online service", 0, "")
	ok(w, s.Settings.Public())
}

// removeChannelLink removes the online copy when a channel is disconnected.
func (s *Server) removeChannelLink(ctx context.Context, channelID string) {
	c, err := s.Store.GetCreatorByChannel(ctx, channelID)
	if err != nil {
		return
	}
	if l, err := s.Store.CreatorLink(ctx, c.ID); err == nil && l != nil {
		s.unpublishLink(ctx, l, "the channel is not connected")
	}
}

// afterAudit shows the new scores on the creator's page at once. A larger
// audit can bring videos with no YouTube Analytics history yet: the sync reads
// that history, and then it uploads the page again.
func (s *Server) afterAudit(c *model.Creator, user string) {
	s.refreshCreatorLink(c.ID)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	acc := s.perfAccountOf(ctx, c.ChannelID)
	if !acc.Connected || !acc.Analytics {
		return
	}
	vids, err := s.Store.ListVideos(ctx, store.VideoFilter{CreatorID: c.ID})
	if err != nil {
		return
	}
	ids := make([]string, 0, len(vids))
	for _, v := range vids {
		ids = append(ids, v.ID)
	}
	rows, err := s.Store.VideoDays(ctx, ids, "", "")
	if err != nil {
		return
	}
	if fresh, _ := insights.SplitByHistory(ids, rows); len(fresh) > 0 {
		s.StartAnalyticsSync(c.ChannelID, acc.ChannelName, user)
	}
}

// refreshCreatorLink uploads the page of one creator again, after a publish,
// so that the creator sees the change at once. No link: nothing to do.
func (s *Server) refreshCreatorLink(creatorID int64) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	l, err := s.Store.CreatorLink(ctx, creatorID)
	if err != nil || l == nil || !s.cloudClient().Configured() {
		return
	}
	c, err := s.Store.GetCreator(ctx, creatorID)
	if err != nil {
		return
	}
	if err := s.publishLink(ctx, l, c); err != nil {
		log.Printf("private link: %v", err)
	}
}

// PublishCreatorLinks is the scheduled round: it keeps the online pages fresh,
// and removes a page when the channel's access has ended.
func (s *Server) PublishCreatorLinks(ctx context.Context) {
	if !s.cloudClient().Configured() {
		return
	}
	links, err := s.Store.ListCreatorLinks(ctx)
	if err != nil {
		log.Printf("private links: %v", err)
		return
	}
	for _, l := range links {
		if ctx.Err() != nil {
			return
		}
		if err := s.keepLinkFresh(ctx, l); err != nil {
			log.Printf("private link of creator %d: %v", l.CreatorID, err)
		}
	}
}

func (s *Server) keepLinkFresh(ctx context.Context, l *model.CreatorLink) error {
	c, err := s.Store.GetCreator(ctx, l.CreatorID)
	if err != nil {
		// The creator was deleted from the studio.
		if err := s.cloudClient().Delete(ctx, l.ID); err != nil {
			return err
		}
		return s.Store.DeleteCreatorLink(ctx, l.CreatorID)
	}
	acc, err := s.Store.GetYouTubeAccount(ctx, c.ChannelID)
	if err != nil {
		if l.PublishedAt != nil {
			s.unpublishLink(ctx, l, "the channel is not connected")
		}
		return nil
	}
	if _, err := s.syncer().Token(ctx, c.ChannelID); err != nil {
		if errors.Is(err, youtube.ErrUnauthorized) {
			if l.PublishedAt != nil {
				s.unpublishLink(ctx, l, "the Google sign-in of the channel ended - the page is offline until the owner connects it again")
			}
			return nil
		}
		return fmt.Errorf("check the sign-in: %w", err) // a network problem: try again later
	}
	// New numbers (a sync) or new scores (an audit, also a scheduled one) make
	// the page old.
	due := l.PublishedAt == nil || time.Since(*l.PublishedAt) > linkRefreshAfter ||
		(acc.SyncedAt != nil && acc.SyncedAt.After(*l.PublishedAt)) ||
		(c.LastAuditAt != nil && c.LastAuditAt.After(*l.PublishedAt))
	if !due {
		return nil
	}
	return s.publishLink(ctx, l, c)
}
