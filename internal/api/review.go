package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"kleos/internal/jobs"
	"kleos/internal/model"
	"kleos/internal/review"
	"kleos/internal/store"
)

type reviewReq struct {
	Target *model.AITarget `json:"target"`
	Force  bool            `json:"force"` // review again even when a current review exists
	Limit  int             `json:"limit"`
}

func (s *Server) reviewTarget(ctx context.Context, in reviewReq) (model.AITarget, error) {
	pref := s.Settings.Get().ThumbReviewTarget
	if in.Target != nil && in.Target.Provider != "" {
		pref = *in.Target
	}
	return review.PickTarget(ctx, s.AI, pref)
}

// reviewVideo runs the AI vision review of one thumbnail.
func (s *Server) reviewVideo(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in reviewReq
	_ = decode(r, &in)
	v, err := s.Store.GetVideo(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	if v.Thumb == nil {
		writeErr(w, http.StatusBadRequest, "this thumbnail has not been analyzed yet - refresh the video first")
		return
	}
	target, err := s.reviewTarget(r.Context(), in)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "%v", err)
		return
	}
	user := userName(r)
	job := s.Jobs.Start("review", "AI thumbnail review · "+trimRunes(v.Title, 50), model.Job{CreatorID: v.CreatorID, VideoID: id, CreatedBy: user},
		func(ctx context.Context, ctl *jobs.Ctl) (any, error) {
			c, err := s.Store.GetCreator(ctx, v.CreatorID)
			if err != nil {
				return nil, err
			}
			ctl.Progress(0.05, "Checking the thumbnail on YouTube")
			if fv, _, err := s.Audit.FreshThumb(ctx, id); err == nil && fv != nil {
				v = fv // the review describes the picture that is live now
			}
			ctl.Progress(0.1, "Looking at the thumbnail with "+target.Provider)
			img, err := s.Audit.Thumbs().CachedImage(ctx, id)
			if err != nil || len(img) == 0 {
				return nil, errors.New("could not load the thumbnail image")
			}
			rv, _, err := review.Review(ctx, s.AI, target, img, v, c, user)
			if err != nil {
				return nil, err
			}
			fresh, err := s.Store.GetVideo(ctx, id)
			if err != nil {
				return nil, err
			}
			fresh.ThumbReview = rv
			if err := s.Store.SaveVideo(ctx, fresh); err != nil {
				return nil, err
			}
			ctl.Progress(0.9, "Re-scoring")
			if _, err := s.Audit.Rescore(ctx, v.CreatorID); err != nil {
				return nil, err
			}
			s.Hub.Publish(jobs.Event{Type: "video", Data: map[string]any{"id": id}})
			s.activityAs(user, "ai.review", fmt.Sprintf("AI reviewed the thumbnail of “%s”: %.1f/10", trimRunes(v.Title, 60), rv.Score), v.CreatorID, id)
			return map[string]any{"review": rv}, nil
		})
	ok(w, job)
}

// reviewCreator reviews the thumbnails of a creator's videos.
func (s *Server) reviewCreator(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	var in reviewReq
	_ = decode(r, &in)
	c, err := s.Store.GetCreator(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	target, err := s.reviewTarget(r.Context(), in)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "%v", err)
		return
	}
	limit := in.Limit
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	user := userName(r)
	job := s.Jobs.Start("review", "AI thumbnail review · "+c.Title, model.Job{CreatorID: id, CreatedBy: user},
		func(ctx context.Context, ctl *jobs.Ctl) (any, error) {
			videos, err := s.Store.ListVideos(ctx, store.VideoFilter{CreatorID: id})
			if err != nil {
				return nil, err
			}
			ctl.Progress(0.03, "Reviewing thumbnails with "+target.Provider)
			n, cost, err := review.Batch(ctx, s.AI, target, c, videos, in.Force, limit, s.Audit.Thumbs().CachedImage, user,
				func(done, total int) {
					ctl.Progress(0.05+0.85*float64(done)/float64(total), fmt.Sprintf("Reviewed %d/%d thumbnails", done, total))
				})
			if err != nil {
				return nil, err
			}
			if n > 0 {
				if err := s.Store.SaveVideos(ctx, videos); err != nil {
					return nil, err
				}
			}
			ctl.Progress(0.95, "Re-scoring")
			cr, err := s.Audit.Rescore(ctx, id)
			if err != nil {
				return nil, err
			}
			msg := fmt.Sprintf("AI reviewed %d thumbnails of %s · thumbnails now %.1f", n, c.Title, cr.Scores.Thumbnail)
			if n == 0 {
				msg = "Every thumbnail of " + c.Title + " already has a current AI review"
			}
			s.activityAs(user, "ai.review", msg, id, "")
			return map[string]any{"reviewed": n, "costUsd": cost, "thumbnail": cr.Scores.Thumbnail}, nil
		})
	ok(w, job)
}

// reviewRules documents the AI review for the Methodology page.
func reviewRules() []model.Rule {
	return []model.Rule{{
		ID: "thumbnail.ai_review", Element: model.ElThumbnail, Label: "AI vision review", Impact: model.ImpactHigh, Weight: 0,
		Rationale: "Pixel metrics cannot see emotion, story or whether the words on the image are readable. A vision model answers a fixed 8-point checklist " +
			"(clear subject, emotion, text readable on a phone, curiosity/story, contrast, simplicity, fit with the title, finish), each 1-5. " +
			"A fixed checklist keeps the answers consistent; the result is cached per image and only counts while the thumbnail stays the same.",
		Pass: "The thumbnail score is (1 - share) x measured score + share x AI review (share 50% by default, Settings -> Scoring). " +
			"Review score = 1 + 9 x (weighted checklist mean - 1) / 4. Checklist points at 2/5 or lower are listed as warnings.",
		Fix: "Fix the problems the review lists first (they are sorted by importance).",
	}}
}
