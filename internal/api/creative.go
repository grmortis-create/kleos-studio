package api

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"kleos/internal/ai"
	"kleos/internal/analysis"
	"kleos/internal/creative"
	"kleos/internal/jobs"
	"kleos/internal/model"
	"kleos/internal/scoring"
)

type imagesReq struct {
	VideoID        string         `json:"videoId"`
	CreatorID      int64          `json:"creatorId"`
	Provider       string         `json:"provider"`
	Model          string         `json:"model"`
	Prompt         string         `json:"prompt"`
	NegativePrompt string         `json:"negativePrompt"`
	Text           string         `json:"text"`      // exact text the image must show
	Mode           string         `json:"mode"`      // with a reference: keep | redesign
	TextStyle      string         `json:"textStyle"` // how the text looks
	Count          int            `json:"count"`
	WorkflowID     string         `json:"workflowId"`
	Seed           int64          `json:"seed"`
	UseThumbnail   bool           `json:"useThumbnail"` // current thumbnail as reference
	Reference      string         `json:"reference"`    // data URL / base64 (optional)
	Params         map[string]any `json:"params"`
}

func decodeDataURL(s string) ([]byte, error) {
	if i := strings.Index(s, ","); strings.HasPrefix(s, "data:") && i > 0 {
		s = s[i+1:]
	}
	return base64.StdEncoding.DecodeString(strings.TrimSpace(s))
}

func (s *Server) generateImages(w http.ResponseWriter, r *http.Request) {
	var in imagesReq
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	if strings.TrimSpace(in.Prompt) == "" {
		writeErr(w, http.StatusBadRequest, "write an image prompt (or let an AI draft one with the thumbnail review)")
		return
	}
	if in.Provider == "" {
		in.Provider = s.Settings.Get().ImageTarget.Provider
		if in.Model == "" {
			in.Model = s.Settings.Get().ImageTarget.Model
		}
	}
	if in.Provider == "" {
		writeErr(w, http.StatusBadRequest, "choose an image generator")
		return
	}
	if in.Count <= 0 {
		in.Count = 2
	}
	if in.Count > 6 {
		in.Count = 6
	}
	var ref []byte
	if in.Reference != "" {
		b, err := decodeDataURL(in.Reference)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "invalid reference image")
			return
		}
		ref = b
	}
	var video *model.Video
	if in.VideoID != "" {
		v, err := s.Store.GetVideo(r.Context(), in.VideoID)
		if err != nil {
			fail(w, err)
			return
		}
		video = v
		in.CreatorID = v.CreatorID
		if in.UseThumbnail && ref == nil {
			_, _, _ = s.Audit.FreshThumb(r.Context(), v.ID)
			if b, err := s.Audit.Thumbs().CachedImage(r.Context(), v.ID); err == nil {
				ref = b
			}
		}
	}
	user := userName(r)
	title := fmt.Sprintf("Thumbnails · %s · %d image(s)", in.Provider, in.Count)
	job := s.Jobs.Start("thumbgen", title, model.Job{CreatorID: in.CreatorID, VideoID: in.VideoID, CreatedBy: user},
		func(ctx context.Context, ctl *jobs.Ctl) (any, error) {
			req := creative.ImageRequest{Provider: in.Provider, Model: in.Model, Prompt: in.Prompt, NegativePrompt: in.NegativePrompt, Text: in.Text, TextStyle: in.TextStyle, Mode: in.Mode,
				Count: in.Count, Width: 1280, Height: 720, Reference: ref, WorkflowID: in.WorkflowID, Seed: in.Seed, Params: in.Params, User: user}
			imgs, err := s.Creative.GenerateImages(ctx, req, ctl.Progress)
			if err != nil {
				return nil, err
			}
			ctl.Progress(0.95, "Scoring images")
			best := 0.0
			for i := range imgs {
				b, err := os.ReadFile(filepath.Join(s.MediaDir, filepath.FromSlash(imgs[i].File)))
				if err != nil {
					continue
				}
				m, err := s.Audit.Thumbs().AnalyzeBytes(b, "generated")
				if err != nil || m == nil {
					continue
				}
				m.URL = imgs[i].URL
				imgs[i].Metrics = m
				imgs[i].Score = scoring.ScoreImage(m).Score
				if imgs[i].Score > best {
					best = imgs[i].Score
				}
			}
			sg := model.Suggestion{Task: model.TaskThumbnailImage, VideoID: in.VideoID, CreatorID: in.CreatorID, Provider: in.Provider,
				Model: firstNonEmpty(in.Model, imgsModel(imgs)), Mode: "image", Status: model.SugDraft, BatchID: ctl.Job().ID, CreatedBy: user,
				Content: model.SuggestionContent{Images: imgs, Thumbnail: &model.ThumbnailIdea{Prompt: in.Prompt, TextOverlay: imgsText(imgs), TextStyle: imgsStyle(imgs)}}, ScoreAfter: best}
			if video != nil && video.Scores != nil {
				sg.ScoreBefore = video.Scores.Thumbnail.Score
			}
			if err := s.Store.SaveSuggestion(context.Background(), &sg); err != nil {
				return nil, err
			}
			s.Hub.Publish(jobs.Event{Type: "suggestion", Data: map[string]any{"id": sg.ID, "videoId": sg.VideoID}})
			s.activityAs(user, "ai.images", fmt.Sprintf("Generated %d thumbnail(s) with %s", len(imgs), in.Provider), in.CreatorID, in.VideoID)
			return map[string]any{"suggestionId": sg.ID, "images": imgs}, nil
		})
	ok(w, job)
}

func imgsModel(imgs []model.GeneratedImage) string {
	if len(imgs) > 0 {
		return imgs[0].Model
	}
	return ""
}

// imgsText and imgsStyle return the text the images were asked to show.
func imgsText(imgs []model.GeneratedImage) string {
	if len(imgs) > 0 {
		return imgs[0].Text
	}
	return ""
}

func imgsStyle(imgs []model.GeneratedImage) string {
	if len(imgs) > 0 {
		return imgs[0].Style
	}
	return ""
}

// scoreImage analyzes an uploaded image (data URL) and scores it as a thumbnail.
func (s *Server) scoreImage(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Image string `json:"image"`
	}
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	b, err := decodeDataURL(in.Image)
	if err != nil || len(b) == 0 {
		writeErr(w, http.StatusBadRequest, "invalid image")
		return
	}
	m, err := s.Audit.Thumbs().AnalyzeBytes(b, "generated")
	if err != nil || m == nil {
		writeErr(w, http.StatusBadRequest, "could not read the image")
		return
	}
	ok(w, map[string]any{"metrics": m, "score": scoring.ScoreImage(m)})
}

// ---------------------------------------------------------------------------
// ComfyUI
// ---------------------------------------------------------------------------

func (s *Server) comfyStatus(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
	defer cancel()
	ok(w, s.Creative.ComfyStatus(ctx))
}

func (s *Server) comfyWorkflows(w http.ResponseWriter, r *http.Request) {
	wf := s.Creative.ComfyWorkflows()
	if wf == nil {
		wf = []model.ComfyWorkflow{}
	}
	ok(w, wf)
}

func (s *Server) comfySaveWorkflow(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name        string `json:"name"`
		Kind        string `json:"kind"`
		Description string `json:"description"`
		Workflow    string `json:"workflow"` // raw API-format JSON text
	}
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	wf, err := s.Creative.SaveWorkflow(in.Name, in.Kind, in.Description, []byte(in.Workflow))
	if err != nil {
		fail(w, err)
		return
	}
	s.activity(r, "comfy.workflow", "Saved ComfyUI workflow "+wf.Name, 0, "")
	ok(w, wf)
}

func (s *Server) comfyDeleteWorkflow(w http.ResponseWriter, r *http.Request) {
	if err := s.Creative.DeleteWorkflow(r.PathValue("id")); err != nil {
		fail(w, err)
		return
	}
	ok(w, map[string]any{"ok": true})
}

func (s *Server) comfyRun(w http.ResponseWriter, r *http.Request) {
	var in struct {
		WorkflowID string         `json:"workflowId"`
		Inputs     map[string]any `json:"inputs"`
		VideoID    string         `json:"videoId"`
		CreatorID  int64          `json:"creatorId"`
	}
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	// Inputs may reference images; only files inside the media folder are allowed.
	for k, v := range in.Inputs {
		str, isStr := v.(string)
		if !isStr || !looksLikePath(str) {
			continue
		}
		abs, err := filepath.Abs(filepath.Join(s.MediaDir, strings.TrimPrefix(filepath.FromSlash(strings.TrimPrefix(str, "/media/")), string(filepath.Separator))))
		if filepath.IsAbs(str) && !strings.HasPrefix(str, "/media/") {
			abs, err = filepath.Abs(str)
		}
		media, _ := filepath.Abs(s.MediaDir)
		if err != nil || !strings.HasPrefix(strings.ToLower(abs), strings.ToLower(media)+string(filepath.Separator)) {
			writeErr(w, http.StatusBadRequest, "input %q must be a file inside the studio media folder", k)
			return
		}
		in.Inputs[k] = abs
	}
	user := userName(r)
	job := s.Jobs.Start("comfy", "ComfyUI · "+in.WorkflowID, model.Job{CreatorID: in.CreatorID, VideoID: in.VideoID, CreatedBy: user},
		func(ctx context.Context, ctl *jobs.Ctl) (any, error) {
			outs, err := s.Creative.RunWorkflow(ctx, in.WorkflowID, in.Inputs, ctl.Progress)
			if err != nil {
				return nil, err
			}
			s.activityAs(user, "comfy.run", fmt.Sprintf("ComfyUI produced %d file(s)", len(outs)), in.CreatorID, in.VideoID)
			return map[string]any{"outputs": outs}, nil
		})
	ok(w, job)
}

// looksLikePath reports whether an input value is a file path (not a prompt).
func looksLikePath(v string) bool {
	if strings.HasPrefix(v, "/media/") || filepath.IsAbs(v) {
		return true
	}
	if len(v) > 2 && v[1] == ':' && (v[2] == '\\' || v[2] == '/') {
		return true
	}
	return false
}

// ---------------------------------------------------------------------------
// Clips (external clip system)
// ---------------------------------------------------------------------------

func (s *Server) clipsStatus(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
	defer cancel()
	ok(w, s.Creative.ClipsStatus(ctx))
}

func (s *Server) listClipJobs(w http.ResponseWriter, r *http.Request) {
	var cid int64
	fmt.Sscan(r.URL.Query().Get("creatorId"), &cid)
	js, err := s.Store.ListClipJobs(r.Context(), cid, queryInt(r, "limit", 50))
	if err != nil {
		fail(w, err)
		return
	}
	ok(w, js)
}

func (s *Server) getClipJob(w http.ResponseWriter, r *http.Request) {
	j, err := s.Store.GetClipJob(r.Context(), r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	ok(w, j)
}

type clipsReq struct {
	creative.ClipRequest
	VideoID      string          `json:"videoId"`
	CreatorID    int64           `json:"creatorId"`
	AutoMetadata bool            `json:"autoMetadata"` // AI writes title/description/tags for each clip
	Target       *model.AITarget `json:"target"`
}

func (s *Server) startClips(w http.ResponseWriter, r *http.Request) {
	var in clipsReq
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	var video *model.Video
	if in.VideoID != "" {
		v, err := s.Store.GetVideo(r.Context(), in.VideoID)
		if err != nil {
			fail(w, err)
			return
		}
		video = v
		in.CreatorID = v.CreatorID
		if in.URL == "" {
			in.URL = "https://www.youtube.com/watch?v=" + v.ID
		}
	}
	if in.URL == "" {
		writeErr(w, http.StatusBadRequest, "choose a video or paste a URL")
		return
	}
	if in.Count <= 0 {
		in.Count = 5
	}
	if in.Aspect == "" {
		in.Aspect = "9:16"
	}
	engine := s.Creative.ActiveEngine()
	wait := 20 * time.Second
	if engine == creative.EngineBuiltin {
		wait = 4 * time.Minute // the engine may still start or update its packages
	}
	ctx, cancel := context.WithTimeout(r.Context(), wait)
	extID, engine, err := s.Creative.StartClipsOn(ctx, engine, in.ClipRequest)
	cancel()
	if err != nil {
		if errors.Is(err, creative.ErrOffline) {
			if engine == creative.EngineBuiltin {
				writeErr(w, http.StatusServiceUnavailable, "%s", strings.TrimPrefix(err.Error(), creative.ErrOffline.Error()+": "))
				return
			}
			writeErr(w, http.StatusServiceUnavailable, "the clip system is not running at %s - start YouTube Automation Studio first, or install the built-in clip engine in Settings → Services", s.Settings.Get().ClipsURL)
			return
		}
		fail(w, err)
		return
	}
	cj := &model.ClipJob{ID: fmt.Sprintf("clip-%d", time.Now().UnixNano()), ExternalID: extID, Engine: engine, VideoID: in.VideoID, CreatorID: in.CreatorID,
		SourceURL: in.URL, Status: model.JobQueued, Message: "Submitted to the clip system"}
	if err := s.Store.SaveClipJob(r.Context(), cj); err != nil {
		fail(w, err)
		return
	}
	user := userName(r)
	label := in.URL
	if video != nil {
		label = video.Title
	}
	job := s.Jobs.Start("clips", "Shorts · "+trimRunes(label, 50), model.Job{CreatorID: in.CreatorID, VideoID: in.VideoID, CreatedBy: user},
		func(ctx context.Context, ctl *jobs.Ctl) (any, error) {
			return s.followClips(ctx, ctl, cj, in, user)
		})
	s.activity(r, "clips.started", "Sent “"+trimRunes(label, 60)+"” to the clip system", in.CreatorID, in.VideoID)
	ok(w, map[string]any{"clipJob": cj, "job": job})
}

// writeClipMetadata writes the title, the description and the tags of each clip with
// the AI. If one AI fails (for example its free quota is used), the next one tries.
// It returns how many clips got new text, how many did not, and the last reason.
func (s *Server) writeClipMetadata(ctx context.Context, cj *model.ClipJob, creator *model.Creator, targets []model.AITarget, names []string, user string, step func(i int)) (done, failed int, why string) {
	if len(targets) == 0 {
		return 0, len(cj.Clips), "no AI is connected"
	}
	for i := range cj.Clips {
		if step != nil {
			step(i)
		}
		cl := &cj.Clips[i]
		v := &model.Video{ID: "clip-" + cl.ID, Title: cl.Title, Description: cl.Description, Tags: cl.Tags, IsShort: true, DurationSec: int(cl.EndSec - cl.StartSec)}
		var out *ai.TaskOutput
		var err error
		for _, t := range targets {
			out, err = s.AI.RunTask(ctx, ai.TaskInput{Task: model.TaskShortsMetadata, Creator: creator, Video: v, Language: s.Settings.Get().AILanguage, User: user,
				Instructions: shortsWordsRule(names)}, t)
			if err == nil || ctx.Err() != nil {
				break
			}
		}
		if err != nil || out == nil || len(out.Content.Titles) == 0 {
			failed++
			if err != nil {
				why = trimRunes(err.Error(), 140)
			}
			continue
		}
		cl.Title = out.Content.Titles[0].Text
		if out.Content.Description != "" {
			cl.Description = out.Content.Description
		}
		if len(out.Content.Tags) > 0 {
			cl.Tags = out.Content.Tags
		}
		done++
	}
	_ = s.Store.SaveClipJob(context.Background(), cj)
	return done, failed, why
}

// POST /api/clips/jobs/{id}/metadata {names}: write the titles again for a finished job.
func (s *Server) rewriteClipMetadata(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Names []string `json:"names"`
	}
	_ = decode(r, &in)
	cj, err := s.Store.GetClipJob(r.Context(), r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	var creator *model.Creator
	if cj.CreatorID != 0 {
		creator, _ = s.Store.GetCreator(r.Context(), cj.CreatorID)
	}
	targets := s.taskTargets(r.Context(), model.TaskShortsMetadata)
	user := userName(r)
	job := s.Jobs.Start("clips", "Titles of the Shorts", model.Job{CreatorID: cj.CreatorID, VideoID: cj.VideoID, CreatedBy: user}, func(ctx context.Context, ctl *jobs.Ctl) (any, error) {
		done, failed, why := s.writeClipMetadata(ctx, cj, creator, targets, in.Names, user, func(i int) {
			ctl.Progress(float64(i)/float64(max(len(cj.Clips), 1)), fmt.Sprintf("Writing the text of clip %d/%d", i+1, len(cj.Clips)))
		})
		s.Hub.Publish(jobs.Event{Type: "clips", Data: map[string]any{"id": cj.ID}})
		if done == 0 && failed > 0 {
			return nil, fmt.Errorf("the AI wrote no title: %s", why)
		}
		ctl.Progress(1, fmt.Sprintf("%d titles written, %d not written", done, failed))
		return map[string]any{"written": done, "failed": failed}, nil
	})
	ok(w, job)
}

// shortsWordsRule keeps the words of a Short as the creator says them: an AI
// that writes Greek titles likes to translate "cookies" into "κουλουράκια".
func shortsWordsRule(names []string) string {
	rule := "Write the title and the description in the OUTPUT LANGUAGE, the way the creator speaks. Inside that text, keep the English words, " +
		"the product names and the shop or brand names as the creator says them (for example cookies, cinnamon roll, cookie dough): " +
		"do not replace them with a translation such as κουλουράκια."
	var clean []string
	for _, n := range names {
		if n = strings.TrimSpace(n); n != "" {
			clean = append(clean, n)
		}
	}
	if len(clean) > 0 {
		rule += " Write these names exactly like this: " + strings.Join(clean, ", ") + "."
	}
	return rule
}

func (s *Server) followClips(ctx context.Context, ctl *jobs.Ctl, cj *model.ClipJob, in clipsReq, user string) (any, error) {
	deadline := time.Now().Add(3 * time.Hour)
	tick := time.NewTicker(4 * time.Second)
	defer tick.Stop()
	for {
		st, err := s.Creative.ClipJobStatusOn(ctx, firstNonEmpty(cj.Engine, creative.EngineExternal), cj.ExternalID)
		if err == nil && st != nil {
			cj.Status, cj.Progress, cj.Message, cj.Raw = st.Status, st.Progress, st.Message, st.Raw
			if len(st.Clips) > 0 {
				cj.Clips = st.Clips
			}
			_ = s.Store.SaveClipJob(context.Background(), cj)
			s.Hub.Publish(jobs.Event{Type: "clips", Data: map[string]any{"id": cj.ID}})
			ctl.Progress(0.05+0.85*st.Progress, firstNonEmpty(st.Message, st.Status))
			switch st.Status {
			case model.JobDone:
				goto finished
			case model.JobError, model.JobCanceled:
				return nil, fmt.Errorf("clip system: %s", firstNonEmpty(st.Message, st.Status))
			}
		}
		if time.Now().After(deadline) {
			return nil, errors.New("clip job timed out")
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-tick.C:
		}
	}
finished:
	if in.AutoMetadata && len(cj.Clips) > 0 {
		var targets []model.AITarget
		if in.Target != nil && in.Target.Provider != "" {
			targets = []model.AITarget{*in.Target}
		} else {
			targets = s.taskTargets(ctx, model.TaskShortsMetadata)
		}
		var creator *model.Creator
		if in.CreatorID != 0 {
			creator, _ = s.Store.GetCreator(ctx, in.CreatorID)
		}
		done, failed, why := s.writeClipMetadata(ctx, cj, creator, targets, in.Keyterms, user, func(i int) {
			ctl.Progress(0.9+0.09*float64(i)/float64(len(cj.Clips)), fmt.Sprintf("Writing metadata for clip %d/%d", i+1, len(cj.Clips)))
		})
		if failed > 0 {
			// The clips stay, with the titles of the engine. Say so, with the reason.
			ctl.Progress(0.985, fmt.Sprintf("The AI wrote the titles of %d of %d clips. The others keep the engine's titles: %s", done, len(cj.Clips), why))
			s.activityAs(user, "clips.titles", fmt.Sprintf("Titles of %d clips were not written: %s", failed, why), cj.CreatorID, cj.VideoID)
		}
	}
	ctl.Progress(0.99, "Rating the Shorts")
	s.rateNewClips(ctx, cj)
	s.activityAs(user, "clips.done", fmt.Sprintf("%d Shorts ready from “%s”", len(cj.Clips), trimRunes(cj.SourceURL, 60)), cj.CreatorID, cj.VideoID)
	return map[string]any{"clipJobId": cj.ID, "clips": len(cj.Clips)}, nil
}

func (s *Server) clipFile(w http.ResponseWriter, r *http.Request)  { s.proxyClip(w, r, false) }
func (s *Server) clipThumb(w http.ResponseWriter, r *http.Request) { s.proxyClip(w, r, true) }

func (s *Server) proxyClip(w http.ResponseWriter, r *http.Request, thumb bool) {
	// Clips of the built-in engine carry ?engine=builtin; others are clips of
	// the external clip system (also every clip made before 1.1).
	engine := creative.EngineExternal
	if r.URL.Query().Get("engine") == creative.EngineBuiltin {
		engine = creative.EngineBuiltin
	}
	rc, ctype, err := s.Creative.ClipFileOn(r.Context(), engine, r.PathValue("clipId"), thumb)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "%v", err)
		return
	}
	defer rc.Close()
	if ctype != "" {
		w.Header().Set("Content-Type", ctype)
	}
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = io.Copy(w, rc)
}

// uploadMedia stores an uploaded image (data URL) as a YouTube-ready 1280x720
// JPEG in the media folder, so it can be scored, chosen and published.
func (s *Server) uploadMedia(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Image string `json:"image"`
	}
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	raw, err := decodeDataURL(in.Image)
	if err != nil || len(raw) == 0 {
		writeErr(w, http.StatusBadRequest, "invalid image")
		return
	}
	jpg, err := analysis.ToThumbnailJPEG(raw)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "could not read the image: %v", err)
		return
	}
	name := make([]byte, 8)
	_, _ = rand.Read(name)
	rel := filepath.ToSlash(filepath.Join("uploads", time.Now().Format("20060102"), hex.EncodeToString(name)+".jpg"))
	abs := filepath.Join(s.MediaDir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		fail(w, err)
		return
	}
	if err := os.WriteFile(abs, jpg, 0o644); err != nil {
		fail(w, err)
		return
	}
	resp := map[string]any{"file": rel, "url": "/media/" + rel, "width": 1280, "height": 720}
	if m, err := s.Audit.Thumbs().AnalyzeBytes(jpg, "generated"); err == nil && m != nil {
		m.URL = "/media/" + rel
		resp["metrics"] = m
		resp["score"] = scoring.ScoreImage(m)
	}
	ok(w, resp)
}
