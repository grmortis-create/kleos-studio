package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"kleos/internal/ai"
	"kleos/internal/audit"
	"kleos/internal/jobs"
	"kleos/internal/model"
	"kleos/internal/socials"
	"kleos/internal/store"
)

// imageProviders are handled by the creative service.
var imageProviders = map[string]bool{"openai-image": true, "gemini-image": true, "comfyui": true, "asset-studio": true, "codex-image": true}

// allProviders lists text and image providers. Probing local servers
// (ComfyUI, Asset Studio, Ollama) takes a moment, so the list is cached for a
// few seconds; configure / detect / test invalidate it.
func (s *Server) allProviders(ctx context.Context) []model.AIProvider {
	s.provMu.Lock()
	if s.provCache != nil && time.Since(s.provAt) < 15*time.Second {
		out := append([]model.AIProvider(nil), s.provCache...)
		s.provMu.Unlock()
		return out
	}
	s.provMu.Unlock()
	out := s.AI.Providers(ctx)
	out = append(out, s.Creative.Providers(ctx)...)
	if out == nil {
		out = []model.AIProvider{}
	}
	s.provMu.Lock()
	s.provCache, s.provAt = out, time.Now()
	s.provMu.Unlock()
	return append([]model.AIProvider(nil), out...)
}

func (s *Server) invalidateProviders() {
	s.provMu.Lock()
	s.provCache = nil
	s.provMu.Unlock()
}

func (s *Server) aiProviders(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	ok(w, s.allProviders(ctx))
}

func (s *Server) aiConfigure(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in model.AIProviderConfig
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	in.ID = id
	defer s.invalidateProviders()
	if imageProviders[id] {
		switch id {
		case "comfyui", "asset-studio":
			if in.BaseURL != "" {
				patch := map[string]string{"comfyUrl": in.BaseURL}
				if id == "asset-studio" {
					patch = map[string]string{"assetStudioUrl": in.BaseURL}
				}
				if _, err := s.Settings.Update(marshalRaw(patch)); err != nil {
					fail(w, err)
					return
				}
			}
		}
		old := s.Store.ProviderConfig(id)
		merged := old
		merged.ID = id
		merged.Enabled = in.Enabled
		if in.APIKey == "-" {
			merged.APIKey = ""
		} else if in.APIKey != "" {
			merged.APIKey = in.APIKey
		}
		if in.BaseURL != "" {
			merged.BaseURL = in.BaseURL
		}
		if in.DefaultModel != "" {
			merged.DefaultModel = in.DefaultModel
		}
		if in.Extra != nil {
			merged.Extra = in.Extra
		}
		if err := s.Store.SaveProviderConfig(merged); err != nil {
			fail(w, err)
			return
		}
	} else if err := s.AI.Configure(in); err != nil {
		fail(w, err)
		return
	}
	s.activity(r, "ai.configured", "Updated AI connection "+id, 0, "")
	for _, p := range s.allProviders(r.Context()) {
		if p.ID == id {
			ok(w, p)
			return
		}
	}
	ok(w, map[string]any{"id": id})
}

func (s *Server) aiTest(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	defer s.invalidateProviders()
	ctx, cancel := context.WithTimeout(r.Context(), 200*time.Second)
	defer cancel()
	if imageProviders[id] {
		start := time.Now()
		for _, p := range s.Creative.Providers(ctx) {
			if p.ID == id {
				ok(w, ai.TestResult{OK: p.Status == "ready", LatencyMs: int(time.Since(start).Milliseconds()), Model: p.DefaultModel,
					Message: firstNonEmpty(p.StatusText, p.Status)})
				return
			}
		}
		writeErr(w, http.StatusNotFound, "unknown provider %s", id)
		return
	}
	res := s.AI.Test(ctx, id)
	ok(w, res)
}

func (s *Server) aiModels(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	if imageProviders[id] {
		for _, p := range s.Creative.Providers(ctx) {
			if p.ID == id {
				ok(w, p.Models)
				return
			}
		}
		ok(w, []string{})
		return
	}
	models, err := s.AI.ListModels(ctx, id)
	if err != nil {
		fail(w, err)
		return
	}
	if models == nil {
		models = []string{}
	}
	ok(w, models)
}

func (s *Server) aiDetect(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	s.AI.Detect(ctx)
	s.invalidateProviders()
	ok(w, s.allProviders(ctx))
}

// ---------------------------------------------------------------------------
// generation
// ---------------------------------------------------------------------------

type generateReq struct {
	Task         string           `json:"task"`
	VideoID      string           `json:"videoId"`
	CreatorID    int64            `json:"creatorId"`
	Targets      []model.AITarget `json:"targets"`
	Language     string           `json:"language"`
	Tone         string           `json:"tone"`
	Count        int              `json:"count"`
	Instructions string           `json:"instructions"`
	Judge        bool             `json:"judge"`
	// Image (data URL, task thumbnail): review this design instead of the
	// live thumbnail, for example an image that the agency uploaded.
	Image     string `json:"image"`
	ImageMode string `json:"imageMode"` // keep (default) | redesign
}

// designReview is added to the instructions when the AI reviews an uploaded
// design instead of the live thumbnail.
const designReview = "The attached image is a NEW DESIGN that the agency made for this video, not the live thumbnail. Critique this design, and write the \"prompt\" as an edit of THIS image into a better, click-worthy thumbnail: keep its subject, person and layout when they work, and fix what is weak."

// designKeep is the review instruction of keep mode (the default): the
// agency keeps the picture and only wants color fixes and a text.
const designKeep = "The attached image is the picture that the agency wants to KEEP for this video (not the live thumbnail). Critique it, but write the \"prompt\" as a LIGHT EDIT only: " +
	"keep the same picture exactly (every person, face, object, logo, the composition, the framing and the background); no cropping, no redrawing, no moving, adding or removing anything; " +
	"only say which corrections of color, contrast, brightness and sharpness help, and keep them subtle. If the picture is already good, say to keep the colors. " +
	"For \"textOverlay\" choose a short bold label that says what the video is, from its title and description (for a highlights video: HIGHLIGHTS; otherwise the result, the number, the verdict or the moment), " +
	"and make it the first of \"textOptions\". In \"textStyle\" describe bold, clean lettering for that type of video, placed over a calm area that covers no face."

// readyTextProviders lists text providers that are ready, API first.
func (s *Server) readyTextProviders(ctx context.Context) []model.AIProvider {
	var out []model.AIProvider
	for _, p := range s.AI.Providers(ctx) {
		if p.Status == "ready" && p.Enabled {
			out = append(out, p)
		}
	}
	return out
}

func (s *Server) defaultTargets(ctx context.Context, task string) []model.AITarget {
	set := s.Settings.Get()
	if t, ok := set.Routing[task]; ok && t.Provider != "" {
		return []model.AITarget{t}
	}
	if len(set.ArenaTargets) > 0 {
		return set.ArenaTargets[:1]
	}
	for _, p := range s.readyTextProviders(ctx) {
		return []model.AITarget{{Provider: p.ID, Model: p.DefaultModel}}
	}
	return nil
}

type taskContext struct {
	creator *model.Creator
	video   *model.Video
	videos  []model.Video
	thumb   []byte
}

func (s *Server) loadTaskContext(ctx context.Context, creatorID int64, videoID string, wantThumb bool) (*taskContext, error) {
	tc := &taskContext{}
	if videoID != "" {
		v, err := s.Store.GetVideo(ctx, videoID)
		if err != nil {
			return nil, fmt.Errorf("video %s: %w", videoID, err)
		}
		tc.video = v
		creatorID = v.CreatorID
	}
	if creatorID != 0 {
		c, err := s.Store.GetCreator(ctx, creatorID)
		if err != nil {
			return nil, fmt.Errorf("creator: %w", err)
		}
		tc.creator = c
		vs, _ := s.Store.ListVideos(ctx, store.VideoFilter{CreatorID: creatorID})
		// best performers first, then recent, max 15 (excluding the video itself)
		sort.SliceStable(vs, func(i, j int) bool { return vs[i].Performance > vs[j].Performance })
		for _, v := range vs {
			if tc.video != nil && v.ID == tc.video.ID {
				continue
			}
			tc.videos = append(tc.videos, lightVideo(v))
			if len(tc.videos) >= 15 {
				break
			}
		}
	}
	if wantThumb && tc.video != nil {
		// The AI must see the thumbnail that is on YouTube now.
		if fresh, changed, err := s.Audit.FreshThumb(ctx, tc.video.ID); err == nil && changed {
			tc.video = fresh
		}
		if b, err := s.Audit.Thumbs().CachedImage(ctx, tc.video.ID); err == nil {
			tc.thumb = b
		}
	}
	return tc, nil
}

func (s *Server) aiGenerate(w http.ResponseWriter, r *http.Request) {
	var in generateReq
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	if in.Task == "" {
		writeErr(w, http.StatusBadRequest, "task is required")
		return
	}
	needVideo := map[string]bool{model.TaskTitles: true, model.TaskDescription: true, model.TaskTags: true, model.TaskThumbnail: true, model.TaskLinks: true, model.TaskFull: true, model.TaskQuick: true}
	if needVideo[in.Task] && in.VideoID == "" {
		writeErr(w, http.StatusBadRequest, "this task needs a video")
		return
	}
	if len(in.Targets) == 0 {
		in.Targets = s.defaultTargets(r.Context(), in.Task)
	}
	if len(in.Targets) == 0 {
		writeErr(w, http.StatusBadRequest, "no AI is connected yet - open AI Hub and connect Claude, OpenAI, DeepSeek, Gemini or a CLI")
		return
	}
	if len(in.Targets) > 8 {
		in.Targets = in.Targets[:8]
	}
	set := s.Settings.Get()
	if in.Language == "" {
		in.Language = set.AILanguage
	}
	if in.Tone == "" {
		in.Tone = set.AITone
	}
	tc, err := s.loadTaskContext(r.Context(), in.CreatorID, in.VideoID, in.Task == model.TaskThumbnail || in.Task == model.TaskFull)
	if err != nil {
		fail(w, err)
		return
	}
	if in.Image != "" && in.Task == model.TaskThumbnail {
		b, err := decodeDataURL(in.Image)
		if err != nil || len(b) == 0 || len(b) > 12<<20 {
			writeErr(w, http.StatusBadRequest, "the design image is not valid (use a PNG, JPG or WebP up to 12 MB)")
			return
		}
		tc.thumb = b
		// The measured facts in the prompt must describe this image too.
		if m, err := s.Audit.Thumbs().AnalyzeBytes(b, "design"); err == nil && m != nil && tc.video != nil {
			v := *tc.video
			v.Thumb = m
			tc.video = &v
		}
		review := designKeep
		if in.ImageMode == "redesign" {
			review = designReview
		}
		in.Instructions = strings.TrimSpace(review + "\n" + in.Instructions)
	}
	user := userName(r)
	label := taskLabel(in.Task)
	subject := ""
	if tc.video != nil {
		subject = tc.video.Title
	} else if tc.creator != nil {
		subject = tc.creator.Title
	}
	title := fmt.Sprintf("%s · %d model(s) · %s", label, len(in.Targets), trimRunes(subject, 50))
	var creatorID int64
	if tc.creator != nil {
		creatorID = tc.creator.ID
	}
	job := s.Jobs.Start("ai", title, model.Job{CreatorID: creatorID, VideoID: in.VideoID, CreatedBy: user}, func(ctx context.Context, ctl *jobs.Ctl) (any, error) {
		return s.runGeneration(ctx, ctl, in, tc, user)
	})
	ok(w, job)
}

type genError struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Error    string `json:"error"`
}

func (s *Server) runGeneration(ctx context.Context, ctl *jobs.Ctl, in generateReq, tc *taskContext, user string) (any, error) {
	batch := ctl.Job().ID
	var scores *model.VideoScores
	if tc.video != nil {
		scores = tc.video.Scores
	}
	base := ai.TaskInput{Task: in.Task, Creator: tc.creator, Video: tc.video, Videos: tc.videos, Scores: scores, ThumbImage: tc.thumb,
		Language: in.Language, Tone: in.Tone, Count: in.Count, Instructions: in.Instructions, User: user}
	if in.Task == model.TaskOutreach {
		base.Instructions = strings.TrimSpace(base.Instructions + "\n" + s.outreachSponsorNote(ctx, tc.creator))
	}
	// Learn from what the agency picked before (titles, descriptions).
	switch in.Task {
	case model.TaskTitles, model.TaskDescription, model.TaskFull, model.TaskQuick:
		var cid int64
		if tc.creator != nil {
			cid = tc.creator.ID
		}
		_, base.Taste = s.taste(ctx, cid)
	}

	var mu sync.Mutex
	var wg sync.WaitGroup
	var saved []model.Suggestion
	var errs []genError
	done := 0
	total := len(in.Targets)
	ctl.Progress(0.03, fmt.Sprintf("Asking %d model(s)", total))
	sem := make(chan struct{}, 4)
	for _, t := range in.Targets {
		wg.Add(1)
		go func(t model.AITarget) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			out, err := s.AI.RunTask(ctx, base, t)
			mu.Lock()
			defer mu.Unlock()
			done++
			if err != nil {
				errs = append(errs, genError{Provider: t.Provider, Model: t.Model, Error: err.Error()})
				ctl.Progress(0.05+0.85*float64(done)/float64(total), fmt.Sprintf("%s failed (%d/%d)", t.Provider, done, total))
				return
			}
			sg := model.Suggestion{Task: in.Task, VideoID: in.VideoID, Provider: firstNonEmpty(out.Response.Provider, t.Provider),
				Model: firstNonEmpty(out.Response.Model, t.Model), Mode: firstNonEmpty(out.Response.Mode, "api"), Content: out.Content,
				CostUSD: out.Response.CostUSD, LatencyMs: out.Response.LatencyMs, BatchID: batch, CreatedBy: user, Status: model.SugDraft}
			if tc.creator != nil {
				sg.CreatorID = tc.creator.ID
			}
			s.rescore(ctx, &sg, tc)
			if err := s.Store.SaveSuggestion(context.Background(), &sg); err != nil {
				errs = append(errs, genError{Provider: t.Provider, Model: t.Model, Error: err.Error()})
				return
			}
			saved = append(saved, sg)
			s.Hub.Publish(jobs.Event{Type: "suggestion", Data: map[string]any{"id": sg.ID, "videoId": sg.VideoID, "batchId": batch}})
			ctl.Progress(0.05+0.85*float64(done)/float64(total), fmt.Sprintf("%s answered (%d/%d)", t.Provider, done, total))
		}(t)
	}
	wg.Wait()
	if len(saved) == 0 {
		msgs := make([]string, 0, len(errs))
		for _, e := range errs {
			msgs = append(msgs, e.Provider+": "+e.Error)
		}
		return map[string]any{"batchId": batch, "errors": errs}, errors.New(strings.Join(msgs, " | "))
	}
	result := map[string]any{"batchId": batch, "errors": errs}
	ids := make([]int64, 0, len(saved))
	best := saved[0]
	for _, sg := range saved {
		ids = append(ids, sg.ID)
		if sg.ScoreAfter > best.ScoreAfter {
			best = sg
		}
	}
	result["suggestionIds"] = ids
	result["bestId"] = best.ID

	// Optional judge: a model compares the candidates.
	if in.Judge && len(saved) > 1 {
		ctl.Progress(0.92, "Judging the answers")
		judge := s.Settings.Get().JudgeTarget
		if judge.Provider == "" {
			judge = in.Targets[0]
		}
		cands := make([]model.SuggestionContent, len(saved))
		for i, sg := range saved {
			cands[i] = sg.Content
		}
		jin := base
		jin.Task = model.TaskJudge
		jin.Candidates = cands
		if out, err := s.AI.RunTask(ctx, jin, judge); err == nil {
			jsg := model.Suggestion{Task: model.TaskJudge, VideoID: in.VideoID, CreatorID: saved[0].CreatorID,
				Provider: firstNonEmpty(out.Response.Provider, judge.Provider), Model: firstNonEmpty(out.Response.Model, judge.Model),
				Mode: out.Response.Mode, Content: out.Content, BatchID: batch, CreatedBy: user, Status: model.SugDraft,
				CostUSD: out.Response.CostUSD, LatencyMs: out.Response.LatencyMs}
			_ = s.Store.SaveSuggestion(context.Background(), &jsg)
			result["judgeId"] = jsg.ID
			if idx, ok := ai.ParseJudgeWinner(out.Content.Text); ok && idx >= 0 && idx < len(saved) {
				result["winnerId"] = saved[idx].ID
			}
		} else {
			result["judgeError"] = err.Error()
		}
	}
	what := taskLabel(in.Task)
	subj := ""
	if tc.video != nil {
		subj = " for “" + trimRunes(tc.video.Title, 60) + "”"
	} else if tc.creator != nil {
		subj = " for " + tc.creator.Title
	}
	var cid int64
	if tc.creator != nil {
		cid = tc.creator.ID
	}
	s.activityAs(user, "ai.generated", fmt.Sprintf("%s from %d model(s)%s", what, len(saved), subj), cid, in.VideoID)
	ctl.Progress(1, fmt.Sprintf("%d answer(s) ready", len(saved)))
	return result, nil
}

// rescore fills ScoreBefore / ScoreAfter (and per-title scores) with our engine.
func (s *Server) rescore(ctx context.Context, sg *model.Suggestion, tc *taskContext) {
	if tc.video == nil {
		if sg.Task == model.TaskShortsMetadata && len(sg.Content.Titles) > 0 {
			for i := range sg.Content.Titles {
				t := sg.Content.Titles[i].Text
				if sc, err := s.Audit.Preview(ctx, audit.Draft{Title: &t}); err == nil {
					sg.Content.Titles[i].Score = sc.Title.Score
				}
			}
		}
		return
	}
	v := tc.video
	base := audit.Draft{CreatorID: v.CreatorID, VideoID: v.ID}
	cur := v.Scores
	if cur == nil {
		if sc, err := s.Audit.Preview(ctx, base); err == nil {
			cur = &sc
		}
	}
	if cur == nil {
		return
	}
	scoreTitles := func() float64 {
		best := 0.0
		for i := range sg.Content.Titles {
			d := base
			t := sg.Content.Titles[i].Text
			d.Title = &t
			if sc, err := s.Audit.Preview(ctx, d); err == nil {
				sg.Content.Titles[i].Score = sc.Title.Score
				if sc.Title.Score > best {
					best = sc.Title.Score
				}
			}
		}
		sort.SliceStable(sg.Content.Titles, func(i, j int) bool { return sg.Content.Titles[i].Score > sg.Content.Titles[j].Score })
		return best
	}
	desc := sg.Content.Description
	if desc != "" && len(sg.Content.Hashtags) > 0 && !strings.Contains(desc, sg.Content.Hashtags[0]) {
		desc = strings.TrimRight(desc, "\n") + "\n\n" + strings.Join(sg.Content.Hashtags, " ")
		sg.Content.Description = desc
	}
	// AI descriptions sometimes drop or change the social links: put the
	// creator's official socials back (same deterministic fix as "Fix links").
	if desc != "" && tc.creator != nil && len(tc.creator.Socials) > 0 {
		lang := "el"
		if tc.creator.Language == "en" {
			lang = "en"
		}
		if fixed := socials.Fix(desc, tc.creator.Socials, nil, lang); fixed.Changed {
			desc = fixed.Description
			sg.Content.Description = desc
		}
	}
	switch sg.Task {
	case model.TaskTitles:
		sg.ScoreBefore = cur.Title.Score
		sg.ScoreAfter = scoreTitles()
	case model.TaskDescription:
		sg.ScoreBefore = cur.Description.Score
		d := base
		d.Description = &desc
		if sc, err := s.Audit.Preview(ctx, d); err == nil {
			sg.ScoreAfter = sc.Description.Score
		}
	case model.TaskTags:
		sg.ScoreBefore = cur.Tags.Score
		d := base
		d.Tags = sg.Content.Tags
		if sc, err := s.Audit.Preview(ctx, d); err == nil {
			sg.ScoreAfter = sc.Tags.Score
		}
	case model.TaskLinks:
		sg.ScoreBefore = cur.Links.Score
		if desc != "" {
			d := base
			d.Description = &desc
			if sc, err := s.Audit.Preview(ctx, d); err == nil {
				sg.ScoreAfter = sc.Links.Score
			}
		}
	case model.TaskThumbnail:
		sg.ScoreBefore = cur.Thumbnail.Score
		if sg.Content.Thumbnail != nil {
			sg.ScoreAfter = sg.Content.Thumbnail.AIScore
		}
	case model.TaskQuick:
		sg.ScoreBefore = cur.Overall
		scoreTitles()
		for i := range sg.Content.Descriptions {
			dt := s.finishDescription(sg.Content.Descriptions[i].Text, sg.Content.Hashtags, tc)
			sg.Content.Descriptions[i].Text = dt
			d := base
			d.Description = &dt
			if sc, err := s.Audit.Preview(ctx, d); err == nil {
				sg.Content.Descriptions[i].Score = sc.Description.Score
			}
		}
		sort.SliceStable(sg.Content.Descriptions, func(i, j int) bool {
			return sg.Content.Descriptions[i].Score > sg.Content.Descriptions[j].Score
		})
		d := base
		if len(sg.Content.Titles) > 0 {
			t := sg.Content.Titles[0].Text
			d.Title = &t
		}
		if len(sg.Content.Descriptions) > 0 {
			sg.Content.Description = sg.Content.Descriptions[0].Text
			dt := sg.Content.Description
			d.Description = &dt
		}
		if len(sg.Content.Tags) > 0 {
			d.Tags = sg.Content.Tags
		}
		if sc, err := s.Audit.Preview(ctx, d); err == nil {
			sg.ScoreAfter = sc.Overall
		}
	case model.TaskFull:
		sg.ScoreBefore = cur.Overall
		scoreTitles()
		d := base
		if len(sg.Content.Titles) > 0 {
			t := sg.Content.Titles[0].Text
			d.Title = &t
		}
		if desc != "" {
			d.Description = &desc
		}
		if len(sg.Content.Tags) > 0 {
			d.Tags = sg.Content.Tags
		}
		if sc, err := s.Audit.Preview(ctx, d); err == nil {
			sg.ScoreAfter = sc.Overall
		}
	}
}

// finishDescription adds the hashtags and puts the official socials back,
// like the single description of the other tasks.
func (s *Server) finishDescription(desc string, hashtags []string, tc *taskContext) string {
	if desc == "" {
		return desc
	}
	if len(hashtags) > 0 && !strings.Contains(desc, hashtags[0]) {
		desc = strings.TrimRight(desc, "\n") + "\n\n" + strings.Join(hashtags, " ")
	}
	if tc.creator != nil && len(tc.creator.Socials) > 0 {
		lang := "el"
		if tc.creator.Language == "en" {
			lang = "en"
		}
		if fixed := socials.Fix(desc, tc.creator.Socials, nil, lang); fixed.Changed {
			desc = fixed.Description
		}
	}
	return desc
}

func taskLabel(task string) string {
	switch task {
	case model.TaskTitles:
		return "Titles"
	case model.TaskDescription:
		return "Description"
	case model.TaskTags:
		return "Tags"
	case model.TaskThumbnail:
		return "Thumbnail review"
	case model.TaskThumbnailImage:
		return "Thumbnail images"
	case model.TaskLinks:
		return "Links fix"
	case model.TaskQuick:
		return "1-click check"
	case model.TaskFull:
		return "Full optimization"
	case model.TaskChannelStrategy:
		return "Channel strategy"
	case model.TaskOutreach:
		return "Outreach e-mail"
	case model.TaskShortsMetadata:
		return "Shorts metadata"
	case model.TaskJudge:
		return "Judge"
	case model.TaskRetention:
		return "Retention review"
	case model.TaskSponsor:
		return "Sponsor pitch"
	case model.TaskBrands:
		return "Find sponsors"
	case model.TaskChannelBrief:
		return "Channel analysis page"
	}
	return task
}

func trimRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

func firstNonEmpty(xs ...string) string {
	for _, x := range xs {
		if strings.TrimSpace(x) != "" {
			return x
		}
	}
	return ""
}

// ---------------------------------------------------------------------------
// chat, usage, arena
// ---------------------------------------------------------------------------

func (s *Server) aiChat(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Target  model.AITarget `json:"target"`
		Prompt  string         `json:"prompt"`
		History []struct {
			Role string `json:"role"`
			Text string `json:"text"`
		} `json:"history"`
		CreatorID int64  `json:"creatorId"`
		VideoID   string `json:"videoId"`
	}
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	if strings.TrimSpace(in.Prompt) == "" {
		writeErr(w, http.StatusBadRequest, "write a question")
		return
	}
	if in.Target.Provider == "" {
		if t := s.defaultTargets(r.Context(), "chat"); len(t) > 0 {
			in.Target = t[0]
		} else {
			writeErr(w, http.StatusBadRequest, "no AI is connected yet")
			return
		}
	}
	tc, err := s.loadTaskContext(r.Context(), in.CreatorID, in.VideoID, false)
	if err != nil {
		fail(w, err)
		return
	}
	var sys strings.Builder
	sys.WriteString("You are the AI copilot inside ViewForge, a YouTube optimization studio for an agency that works with Greek creators. ")
	sys.WriteString("Answer concisely and concretely, with actionable advice. Use the language of the question (Greek or English). Use Markdown.\n")
	if tc.creator != nil {
		c := tc.creator
		fmt.Fprintf(&sys, "\nCHANNEL: %s (%s), %d subscribers, niche %q, language %s. Scores (1-10): overall %.1f, titles %.1f, thumbnails %.1f, descriptions %.1f, tags %.1f, links %.1f.\n",
			c.Title, c.Handle, c.Subscribers, c.Category, c.Language, c.Scores.Overall, c.Scores.Title, c.Scores.Thumbnail, c.Scores.Description, c.Scores.Tags, c.Scores.Links)
		for i, is := range c.Scores.TopIssues {
			if i >= 6 {
				break
			}
			fmt.Fprintf(&sys, "- issue: %s (%d/%d videos) - fix: %s\n", is.Label, is.Count, is.Total, is.Fix)
		}
		for i, v := range tc.videos {
			if i >= 8 {
				break
			}
			ov := 0.0
			if v.Scores != nil {
				ov = v.Scores.Overall
			}
			fmt.Fprintf(&sys, "- video: %q · %d views · perf %.2fx · score %.1f\n", v.Title, v.Views, v.Performance, ov)
		}
	}
	if tc.video != nil {
		v := tc.video
		fmt.Fprintf(&sys, "\nVIDEO: %q\nDESCRIPTION:\n%s\nTAGS: %s\n", v.Title, trimRunes(v.Description, 2500), strings.Join(v.Tags, ", "))
	}
	var prompt strings.Builder
	for _, h := range in.History {
		if len(prompt.String()) > 12000 {
			break
		}
		fmt.Fprintf(&prompt, "%s: %s\n\n", strings.ToUpper(h.Role), h.Text)
	}
	prompt.WriteString("USER: " + in.Prompt)
	ctx, cancel := context.WithTimeout(r.Context(), 200*time.Second)
	defer cancel()
	res, err := s.AI.Complete(ctx, ai.Request{Provider: in.Target.Provider, Model: in.Target.Model, System: sys.String(),
		Prompt: prompt.String(), MaxTokens: 4000, Task: "chat", User: userName(r)})
	if err != nil {
		fail(w, err)
		return
	}
	ok(w, res)
}

func (s *Server) aiUsage(w http.ResponseWriter, r *http.Request) {
	days := queryInt(r, "days", 30)
	rows, perDay, recent, err := s.Store.UsageSummary(r.Context(), time.Now().AddDate(0, 0, -days))
	if err != nil {
		fail(w, err)
		return
	}
	var calls, errs int
	var cost float64
	var in, out int64
	for _, row := range rows {
		calls += row.Calls
		errs += row.Errors
		cost += row.CostUSD
		in += row.InTokens
		out += row.OutTokens
	}
	ok(w, map[string]any{"rows": rows, "days": perDay, "recent": recent,
		"totals": map[string]any{"calls": calls, "errors": errs, "costUsd": cost, "inTokens": in, "outTokens": out}})
}

func (s *Server) aiArena(w http.ResponseWriter, r *http.Request) {
	rows, err := s.Store.Arena(r.Context(), r.URL.Query().Get("task"))
	if err != nil {
		fail(w, err)
		return
	}
	ok(w, rows)
}

// createSuggestion stores a suggestion written outside the studio's own AI
// calls (MCP agents, scripts, humans). It is re-scored with our engine.
func (s *Server) createSuggestion(w http.ResponseWriter, r *http.Request) {
	var in struct {
		VideoID   string                  `json:"videoId"`
		CreatorID int64                   `json:"creatorId"`
		Task      string                  `json:"task"`
		Provider  string                  `json:"provider"`
		Model     string                  `json:"model"`
		Mode      string                  `json:"mode"`
		Content   model.SuggestionContent `json:"content"`
	}
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	if in.Task == "" {
		writeErr(w, http.StatusBadRequest, "task is required")
		return
	}
	tc, err := s.loadTaskContext(r.Context(), in.CreatorID, in.VideoID, false)
	if err != nil {
		fail(w, err)
		return
	}
	sg := model.Suggestion{Task: in.Task, VideoID: in.VideoID, Provider: firstNonEmpty(in.Provider, "manual"), Model: in.Model,
		Mode: firstNonEmpty(in.Mode, "manual"), Content: in.Content, Status: model.SugDraft, CreatedBy: userName(r)}
	if tc.creator != nil {
		sg.CreatorID = tc.creator.ID
	}
	s.rescore(r.Context(), &sg, tc)
	if err := s.Store.SaveSuggestion(r.Context(), &sg); err != nil {
		fail(w, err)
		return
	}
	s.Hub.Publish(jobs.Event{Type: "suggestion", Data: map[string]any{"id": sg.ID, "videoId": sg.VideoID}})
	s.activity(r, "ai.suggestion", fmt.Sprintf("%s saved a %s suggestion", sg.Provider, taskLabel(sg.Task)), sg.CreatorID, sg.VideoID)
	ok(w, sg)
}
