package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"kleos/internal/analysis"
	"kleos/internal/jobs"
	"kleos/internal/model"
	"kleos/internal/youtube"
)

const oauthStateCookie = "kleos_oauth_state"

func (s *Server) oauthApp(r *http.Request) (youtube.OAuthApp, error) {
	set := s.Settings.Get()
	if set.GoogleClientID == "" || set.GoogleClientSecret == "" {
		return youtube.OAuthApp{}, errors.New("add a Google OAuth client id and secret in Settings → Publishing first")
	}
	scheme := "http"
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	host := r.Host
	return youtube.OAuthApp{ClientID: set.GoogleClientID, ClientSecret: set.GoogleClientSecret,
		RedirectURL: scheme + "://" + host + "/api/youtube/oauth/callback"}, nil
}

func (s *Server) ytAccounts(w http.ResponseWriter, r *http.Request) {
	a, err := s.Store.ListYouTubeAccounts(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	ok(w, a)
}

func (s *Server) ytDisconnect(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	channelID := ""
	if accs, err := s.Store.ListYouTubeAccounts(r.Context()); err == nil {
		for _, a := range accs {
			if a.ID == id {
				channelID = a.ChannelID
			}
		}
	}
	if err := s.Store.DeleteYouTubeAccount(r.Context(), id); err != nil {
		fail(w, err)
		return
	}
	if channelID != "" {
		s.removeChannelLink(r.Context(), channelID)
	}
	ok(w, map[string]any{"ok": true})
}

func (s *Server) ytOAuthStart(w http.ResponseWriter, r *http.Request) {
	app, err := s.oauthApp(r)
	if err != nil {
		http.Redirect(w, r, "/settings?tab=publishing&error="+urlEscape(err.Error()), http.StatusFound)
		return
	}
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	state := hex.EncodeToString(b)
	http.SetCookie(w, &http.Cookie{Name: oauthStateCookie, Value: state, Path: "/", HttpOnly: true, MaxAge: 600, SameSite: http.SameSiteLaxMode})
	http.Redirect(w, r, app.AuthURL(state), http.StatusFound)
}

func urlEscape(s string) string {
	r := strings.NewReplacer(" ", "+", "&", "%26", "#", "%23", "?", "%3F", "=", "%3D")
	return r.Replace(s)
}

func (s *Server) ytOAuthCallback(w http.ResponseWriter, r *http.Request) {
	back := "/settings?tab=publishing"
	q := r.URL.Query()
	if e := q.Get("error"); e != "" {
		http.Redirect(w, r, back+"&error="+urlEscape("Google said: "+e), http.StatusFound)
		return
	}
	c, err := r.Cookie(oauthStateCookie)
	if err != nil || c.Value == "" || c.Value != q.Get("state") {
		http.Redirect(w, r, back+"&error="+urlEscape("the sign-in expired, try again"), http.StatusFound)
		return
	}
	app, err := s.oauthApp(r)
	if err != nil {
		http.Redirect(w, r, back+"&error="+urlEscape(err.Error()), http.StatusFound)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	tok, err := app.Exchange(ctx, q.Get("code"))
	if err != nil {
		http.Redirect(w, r, back+"&error="+urlEscape(err.Error()), http.StatusFound)
		return
	}
	acc, err := s.saveChannel(ctx, tok, "You")
	if err != nil {
		http.Redirect(w, r, back+"&error="+urlEscape(err.Error()), http.StatusFound)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: oauthStateCookie, Value: "", Path: "/", MaxAge: -1})
	http.Redirect(w, r, back+"&connected="+urlEscape(acc.ChannelName), http.StatusFound)
}

// token returns a fresh token for a channel.
func (s *Server) token(r *http.Request, channelID string) (*youtube.Token, error) {
	raw, err := s.Store.YouTubeToken(r.Context(), channelID)
	if err != nil {
		return nil, errors.New("this channel is not connected for publishing - connect it in Settings → Publishing (the channel owner must sign in with Google)")
	}
	var tok youtube.Token
	if err := json.Unmarshal([]byte(raw), &tok); err != nil {
		return nil, err
	}
	app, err := s.oauthApp(r)
	if err != nil {
		return nil, err
	}
	nt, err := app.Refresh(r.Context(), &tok)
	if err != nil {
		return nil, fmt.Errorf("refresh Google token: %w", err)
	}
	if nt.AccessToken != tok.AccessToken {
		b, _ := json.Marshal(nt)
		_ = s.Store.UpdateYouTubeToken(r.Context(), channelID, string(b))
	}
	return nt, nil
}

type publishReq struct {
	Title        *string  `json:"title"`
	Description  *string  `json:"description"`
	Tags         []string `json:"tags"`
	Image        string   `json:"image"` // media file (relative to the media dir)
	SuggestionID int64    `json:"suggestionId"`
}

func (s *Server) publishVideo(w http.ResponseWriter, r *http.Request) {
	var in struct {
		publishReq
		Publish *bool `json:"publish"`
	}
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	publish := in.Publish == nil || *in.Publish
	res, err := s.applyChanges(r, r.PathValue("id"), in.publishReq, publish)
	if err != nil {
		fail(w, err)
		return
	}
	ok(w, res)
}

// staleAfterPublish reports whether YouTube returned older text than what
// was just published (it can lag for a short time).
func staleAfterPublish(v *model.Video, title, desc *string, tags []string) bool {
	if v == nil {
		return false
	}
	if title != nil && v.Title != *title {
		return true
	}
	if desc != nil && strings.TrimSpace(v.Description) != strings.TrimSpace(*desc) {
		return true
	}
	return tags != nil && strings.Join(v.Tags, ",") != strings.Join(tags, ",")
}

// applyChanges records the edits and, when publish is true, sends them to YouTube.
func (s *Server) applyChanges(r *http.Request, videoID string, p publishReq, publish bool) (map[string]any, error) {
	ctx := r.Context()
	v, err := s.Store.GetVideo(ctx, videoID)
	if err != nil {
		return nil, err
	}
	if p.Title == nil && p.Description == nil && p.Tags == nil && p.Image == "" {
		return nil, errors.New("nothing to apply - choose a title, description, tags or a thumbnail")
	}
	// Publish only what the creator's agreement allows (checked before any work).
	if publish {
		var fields []string
		if p.Title != nil {
			fields = append(fields, "title")
		}
		if p.Description != nil {
			fields = append(fields, "description")
		}
		if p.Tags != nil {
			fields = append(fields, "tags")
		}
		if p.Image != "" {
			fields = append(fields, "thumbnail")
		}
		if err := s.checkAgreement(ctx, v.CreatorID, fields...); err != nil {
			return nil, err
		}
	}
	if p.Title != nil && len([]rune(*p.Title)) > 100 {
		return nil, errors.New("the title is longer than 100 characters")
	}
	var imgBytes []byte
	if p.Image != "" {
		clean := filepath.Clean(filepath.FromSlash(p.Image))
		if strings.Contains(clean, "..") {
			return nil, errors.New("invalid image path")
		}
		b, err := os.ReadFile(filepath.Join(s.MediaDir, clean))
		if err != nil {
			return nil, fmt.Errorf("read image: %w", err)
		}
		if imgBytes, err = analysis.ToThumbnailJPEG(b); err != nil {
			return nil, err
		}
	}
	published := false
	if publish {
		tok, err := s.token(r, v.ChannelID)
		if err != nil {
			return nil, err
		}
		pctx, cancel := context.WithTimeout(ctx, 60*time.Second)
		defer cancel()
		if p.Title != nil || p.Description != nil || p.Tags != nil {
			if err := youtube.UpdateVideoMetadata(pctx, tok, v.ID, p.Title, p.Description, p.Tags); err != nil {
				return nil, fmt.Errorf("YouTube update failed: %w", err)
			}
		}
		if imgBytes != nil {
			if err := youtube.SetThumbnail(pctx, tok, v.ID, imgBytes, "image/jpeg"); err != nil {
				return nil, fmt.Errorf("YouTube thumbnail upload failed: %w", err)
			}
		}
		published = true
	}
	user := userName(r)
	var changes []model.Change
	add := func(field, old, nv string) {
		ch := model.Change{VideoID: v.ID, CreatorID: v.CreatorID, Field: field, OldValue: old, NewValue: nv,
			SuggestionID: p.SuggestionID, Published: published, User: user}
		if err := s.Store.AddChange(ctx, &ch); err == nil {
			changes = append(changes, ch)
		}
	}
	if p.Title != nil {
		add("title", v.Title, *p.Title)
	}
	if p.Description != nil {
		add("description", v.Description, *p.Description)
	}
	if p.Tags != nil {
		add("tags", strings.Join(v.Tags, ", "), strings.Join(p.Tags, ", "))
	}
	if p.Image != "" {
		add("thumbnail", v.ThumbnailURL, "/media/"+filepath.ToSlash(p.Image))
	}
	verb := "Marked as applied"
	if published {
		verb = "Published to YouTube"
		id := v.ID
		// Show the result at once: YouTube needs some time before it delivers
		// the new text and picture to readers.
		if _, err := s.Audit.ApplyPublished(ctx, id, p.Title, p.Description, p.Tags, imgBytes); err == nil {
			s.Hub.Publish(jobs.Event{Type: "video", Data: map[string]any{"id": id}})
		}
		title, desc, tags := p.Title, p.Description, p.Tags
		s.Jobs.Start("refresh", "Refresh after publish · "+trimRunes(v.Title, 40), model.Job{CreatorID: v.CreatorID, VideoID: id, CreatedBy: user},
			func(ctx context.Context, ctl *jobs.Ctl) (any, error) {
				select {
				case <-time.After(5 * time.Second): // give YouTube a moment
				case <-ctx.Done():
					return nil, ctx.Err()
				}
				fresh, err := s.Audit.RefreshVideo(ctx, id)
				if err == nil && staleAfterPublish(fresh, title, desc, tags) {
					// YouTube still sent the old text: keep what was published.
					_, _ = s.Audit.ApplyPublished(ctx, id, title, desc, tags, nil)
				}
				s.Hub.Publish(jobs.Event{Type: "video", Data: map[string]any{"id": id}})
				s.refreshCreatorLink(v.CreatorID) // the creator sees the change at once
				if err != nil {
					// A private video cannot be read back; the published values are stored already.
					return map[string]any{"note": "kept the published values: " + err.Error()}, nil
				}
				return nil, nil
			})
	}
	fields := make([]string, 0, len(changes))
	for _, c := range changes {
		fields = append(fields, c.Field)
	}
	s.activity(r, "publish", fmt.Sprintf("%s: %s of “%s”", verb, strings.Join(fields, ", "), trimRunes(v.Title, 60)), v.CreatorID, v.ID)
	return map[string]any{"published": published, "changes": changes}, nil
}
