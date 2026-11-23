package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"kleos/internal/model"
	"kleos/internal/youtube"
)

// Fix a video before it goes public: open an unlisted video by its link (or
// a private / scheduled one of a connected channel), optimize it, publish the
// fixes, then change its visibility.

type importReq struct {
	URL string `json:"url"` // video link (unlisted links work) or id
}

// POST /api/videos/import
func (s *Server) importVideo(w http.ResponseWriter, r *http.Request) {
	var in importReq
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	id := youtube.ParseVideoID(strings.TrimSpace(in.URL))
	if id == "" {
		writeErr(w, http.StatusBadRequest, "paste the link of a YouTube video (unlisted links and YouTube Studio links work)")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()

	// 1. A connected channel that owns the video sees it even when private.
	var v *model.Video
	owner := false
	if accs, err := s.Store.ListYouTubeAccounts(ctx); err == nil {
		for _, a := range accs {
			tok, err := s.syncer().Token(ctx, a.ChannelID)
			if err != nil {
				continue
			}
			if ov, err := youtube.OwnerVideo(ctx, tok, id); err == nil && ov.ChannelID == a.ChannelID {
				v, owner = ov, true
				break
			}
		}
	}
	yt := s.Audit.YouTube()
	// 2. Otherwise the public reader (unlisted videos are readable by link).
	if v == nil {
		pv, err := yt.GetVideo(ctx, id)
		if err != nil {
			if errors.Is(err, youtube.ErrNotFound) {
				writeErr(w, http.StatusNotFound, "YouTube does not show this video: if it is private, connect its channel in Settings → Publishing first")
				return
			}
			fail(w, err)
			return
		}
		v = pv
	}
	if owner && v.DurationSec > 0 && v.DurationSec <= 180 {
		if short, err := yt.IsShort(ctx, id); err == nil {
			v.IsShort = short
		}
	}
	stored, err := s.Audit.ImportVideo(ctx, v)
	if err != nil {
		fail(w, err)
		return
	}
	s.activity(r, "video.imported", "Opened “"+trimRunes(stored.Title, 80)+"” ("+firstNonEmpty(stored.Privacy, "video")+") to fix it before it goes public", stored.CreatorID, stored.ID)
	ok(w, map[string]any{"video": stored, "connected": owner || s.channelConnected(ctx, stored.ChannelID)})
}

func (s *Server) channelConnected(ctx context.Context, channelID string) bool {
	_, err := s.Store.GetYouTubeAccount(ctx, channelID)
	return err == nil
}

type draftChannel struct {
	ChannelID   string        `json:"channelId"`
	ChannelName string        `json:"channelName"`
	Videos      []model.Video `json:"videos"`
	InStudio    []string      `json:"inStudio"` // ids already in the studio
	Error       string        `json:"error,omitempty"`
}

// GET /api/youtube/drafts: unlisted, private and scheduled uploads of the
// connected channels.
func (s *Server) youtubeDrafts(w http.ResponseWriter, r *http.Request) {
	accs, err := s.Store.ListYouTubeAccounts(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	out := []draftChannel{}
	for _, a := range accs {
		dc := draftChannel{ChannelID: a.ChannelID, ChannelName: a.ChannelName, Videos: []model.Video{}, InStudio: []string{}}
		ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
		tok, err := s.syncer().Token(ctx, a.ChannelID)
		if err == nil {
			var vs []model.Video
			vs, err = youtube.OwnerVideos(ctx, tok, 100)
			for _, v := range vs {
				if v.Privacy == youtube.VisibilityPublic && v.PublishAt == nil {
					continue
				}
				dc.Videos = append(dc.Videos, v)
				if _, e := s.Store.GetVideo(ctx, v.ID); e == nil {
					dc.InStudio = append(dc.InStudio, v.ID)
				}
			}
		}
		cancel()
		if err != nil {
			dc.Error = err.Error()
		}
		out = append(out, dc)
	}
	ok(w, out)
}

type visibilityReq struct {
	Privacy   string     `json:"privacy"`   // public | unlisted | private
	PublishAt *time.Time `json:"publishAt"` // schedule (the video stays private until then)
}

// POST /api/videos/{id}/visibility
func (s *Server) setVisibility(w http.ResponseWriter, r *http.Request) {
	v, err := s.Store.GetVideo(r.Context(), r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	var in visibilityReq
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	tok, err := s.token(r, v.ChannelID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "%v", err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if err := youtube.SetVisibility(ctx, tok, v.ID, in.Privacy, in.PublishAt); err != nil {
		if errors.Is(err, youtube.ErrInvalidInput) {
			writeErr(w, http.StatusBadRequest, "%v", err)
			return
		}
		fail(w, err)
		return
	}
	v.Privacy, v.PublishAt = in.Privacy, nil
	msg := "Made “" + trimRunes(v.Title, 80) + "” " + in.Privacy
	if in.PublishAt != nil {
		t := in.PublishAt.UTC()
		v.Privacy, v.PublishAt = youtube.VisibilityPrivate, &t
		msg = "Scheduled “" + trimRunes(v.Title, 80) + "” for " + t.Format("2006-01-02 15:04 UTC")
	}
	if err := s.Store.SaveVideo(r.Context(), v); err != nil {
		fail(w, err)
		return
	}
	s.activity(r, "publish.visibility", msg, v.CreatorID, v.ID)
	ok(w, v)
}
