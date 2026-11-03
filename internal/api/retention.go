package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"kleos/internal/ai"
	"kleos/internal/insights"
	"kleos/internal/jobs"
	"kleos/internal/model"
	"kleos/internal/youtube"
)

// retentionFewViews: below this the curve is mostly noise, so the page warns.
const retentionFewViews = 500

// retentionCurve reads the retention curve of a video from YouTube Analytics.
func (s *Server) retentionCurve(ctx context.Context, v *model.Video) ([]youtube.RetentionPoint, *youtube.Token, error) {
	tok, err := s.syncer().Token(ctx, v.ChannelID)
	if err != nil {
		return nil, nil, err
	}
	end := time.Now().UTC().AddDate(0, 0, -2)
	start := v.PublishedAt
	if start.IsZero() {
		start = end.AddDate(-1, 0, 0)
	}
	if !start.Before(end) {
		return nil, tok, nil // too new: YouTube reports about 2 days late
	}
	pts, err := youtube.Retention(ctx, tok, v.ID, start, end)
	return pts, tok, err
}

// GET /api/videos/{id}/retention
func (s *Server) videoRetention(w http.ResponseWriter, r *http.Request) {
	v, err := s.Store.GetVideo(r.Context(), r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	acc := s.perfAccountOf(r.Context(), v.ChannelID)
	resp := map[string]any{"account": acc}
	if !acc.Connected || !acc.Analytics {
		ok(w, resp)
		return
	}
	if review, err := s.Store.RetentionReview(r.Context(), v.ID); err == nil && review != nil {
		resp["review"] = review
	}
	ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
	defer cancel()
	pts, _, err := s.retentionCurve(ctx, v)
	if err != nil {
		resp["error"] = err.Error()
		ok(w, resp)
		return
	}
	resp["points"] = pts
	resp["facts"] = insights.AnalyzeRetention(pts, v.DurationSec)
	resp["fewViews"] = v.Views < retentionFewViews
	ok(w, resp)
}

// POST /api/videos/{id}/retention-review {target?}
func (s *Server) retentionReview(w http.ResponseWriter, r *http.Request) {
	v, err := s.Store.GetVideo(r.Context(), r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	var in struct {
		Target *model.AITarget `json:"target"`
	}
	_ = decode(r, &in)
	var target model.AITarget
	if in.Target != nil && in.Target.Provider != "" {
		target = *in.Target
	} else if t := s.defaultTargets(r.Context(), model.TaskRetention); len(t) > 0 {
		target = t[0]
	} else {
		writeErr(w, http.StatusBadRequest, "no AI is connected yet - open AI Hub and connect Claude, OpenAI, DeepSeek, Gemini or a CLI")
		return
	}
	user := userName(r)
	job := s.Jobs.Start("ai", "Retention review · "+trimRunes(v.Title, 50), model.Job{CreatorID: v.CreatorID, VideoID: v.ID, CreatedBy: user},
		func(ctx context.Context, ctl *jobs.Ctl) (any, error) {
			return s.runRetentionReview(ctx, ctl, v, target, user)
		})
	ok(w, job)
}

func (s *Server) runRetentionReview(ctx context.Context, ctl *jobs.Ctl, v *model.Video, target model.AITarget, user string) (any, error) {
	ctl.Progress(0.05, "Reading the retention of the video")
	pts, tok, err := s.retentionCurve(ctx, v)
	if err != nil {
		return nil, err
	}
	if len(pts) == 0 {
		return nil, errors.New("YouTube has no retention data for this video yet - it needs more views, and new videos come about 2 days late")
	}
	facts := insights.AnalyzeRetention(pts, v.DurationSec)

	lang := "el"
	if c, err := s.Store.GetCreator(ctx, v.CreatorID); err == nil && c.Language == "en" {
		lang = "en"
	}
	ctl.Progress(0.2, "Reading the captions of the video")
	captions, capErr := youtube.OwnerCaptions(ctx, tok, v.ID, lang)
	if capErr != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	// Without captions the review still gives the times and general fixes.

	ctl.Progress(0.35, "AI review with "+target.Provider)
	sys, prompt := insights.RetentionPrompt(v.Title, facts, captions, lang)
	resp, err := s.AI.Complete(ctx, ai.Request{Provider: target.Provider, Model: target.Model, System: sys, Prompt: prompt,
		JSON: true, Task: model.TaskRetention, User: user})
	if err != nil {
		return nil, err
	}
	review, err := insights.ParseRetentionReview(resp.Text, facts)
	if err != nil {
		return nil, err
	}
	review.VideoID, review.Provider, review.Model, review.HasCaptions = v.ID, resp.Provider, resp.Model, len(captions) > 0
	if err := s.Store.SaveRetentionReview(context.Background(), review); err != nil {
		return nil, err
	}
	s.activityAs(user, "ai.retention", "Retention review of “"+trimRunes(v.Title, 60)+"”", v.CreatorID, v.ID)
	ctl.Progress(1, "Review ready")
	return map[string]any{"videoId": v.ID, "hasCaptions": review.HasCaptions}, nil
}
