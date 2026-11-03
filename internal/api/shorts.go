package api

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"kleos/internal/ai"
	"kleos/internal/audit"
	"kleos/internal/creative"
	"kleos/internal/jobs"
	"kleos/internal/model"
	"kleos/internal/shorts"
)

// Viral-potential rating of Shorts made by the built-in clip engine:
// measured signals (engine /features) blended with an AI review of the
// transcript and four frames (internal/shorts).

var clipIDRe = regexp.MustCompile(`^[0-9]{1,18}$`)

// engineProject is the part of the engine's /project that ViewForge reads.
type engineProject struct {
	Clip struct {
		ID             json.Number `json:"id"`
		Title          string      `json:"title"`
		Caption        string      `json:"caption"`
		Hashtags       []string    `json:"hashtags"`
		CurrentVersion json.Number `json:"current_version"`
	} `json:"clip"`
	Edit struct {
		Layout   string `json:"layout"`
		Captions struct {
			Enabled *bool `json:"enabled"`
		} `json:"captions"`
	} `json:"edit"`
	Transcript struct {
		Language string `json:"language"`
	} `json:"transcript"`
	Captions struct {
		Words []struct {
			Start float64 `json:"start"`
			End   float64 `json:"end"`
			Word  string  `json:"word"`
			Text  string  `json:"text"`
		} `json:"words"`
	} `json:"captions"`
	Versions []struct {
		ID     json.Number `json:"id"`
		Width  int         `json:"width"`
		Height int         `json:"height"`
	} `json:"versions"`
}

func num(m map[string]any, keys ...string) *float64 {
	for _, k := range keys {
		switch v := m[k].(type) {
		case float64:
			return &v
		case json.Number:
			if f, err := v.Float64(); err == nil {
				return &f
			}
		}
	}
	return nil
}

func boolean(m map[string]any, key string) *bool {
	if v, ok := m[key].(bool); ok {
		return &v
	}
	return nil
}

func str(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return s
}

// featuresFrom maps the engine's feature JSON to the rubric's inputs.
func featuresFrom(m map[string]any, p *engineProject) shorts.Features {
	f := shorts.Features{
		FirstWordSec: num(m, "first_word_sec"), HookText: str(m, "hook_text"), EndsOnSentence: boolean(m, "ends_on_sentence"),
		SilenceRatio: num(m, "silence_ratio"), LongestSilenceSec: num(m, "longest_silence_sec"), LoudnessLUFS: num(m, "loudness_lufs"),
		LoudnessPeakRatio: num(m, "loudness_peak_ratio"), CutsPer10s: num(m, "cuts_per_10s"), FaceCoverage: num(m, "face_coverage"),
		FaceSize: num(m, "face_size"), CaptionCoverage: num(m, "caption_coverage"), ReplayPeakOverlap: num(m, "replay_peak_overlap"),
		LoopHint: num(m, "loop_hint"), Variant: "captioned", Width: 1080, Height: 1920,
	}
	if d := num(m, "duration_sec"); d != nil {
		f.DurationSec = *d
	}
	if w := num(m, "words_per_sec"); w != nil {
		f.WordsPerSec = *w
	}
	if w := num(m, "words_per_sec_hook"); w != nil {
		f.WordsPerSecHook = *w
	}
	if p != nil {
		f.Layout = p.Edit.Layout
		f.Language = p.Transcript.Language
		if p.Edit.Captions.Enabled != nil && !*p.Edit.Captions.Enabled {
			f.CaptionCoverage = nil // captions turned off on purpose: not scored
		}
		for _, v := range p.Versions {
			if v.ID.String() == p.Clip.CurrentVersion.String() && v.Width > 0 && v.Height > 0 {
				f.Width, f.Height = v.Width, v.Height
			}
		}
	}
	return f
}

// findClip returns the clip job and the index of a built-in clip.
func (s *Server) findClip(ctx context.Context, clipID string) (*model.ClipJob, int) {
	js, err := s.Store.ListClipJobs(ctx, 0, 500)
	if err != nil {
		return nil, -1
	}
	for i := range js {
		if js[i].Engine != creative.EngineBuiltin {
			continue
		}
		for k := range js[i].Clips {
			if js[i].Clips[k].ID == clipID {
				return &js[i], k
			}
		}
	}
	return nil, -1
}

// rateClip computes the rating of a built-in clip (with a stored or new AI review).
func (s *Server) rateClip(ctx context.Context, clipID string, review *shorts.AIReview, creatorID int64) (shorts.Report, shorts.Features, *engineProject, error) {
	var feats map[string]any
	if err := s.Creative.EngineJSON(ctx, "/api/clips/"+clipID+"/features", &feats); err != nil {
		return shorts.Report{}, shorts.Features{}, nil, err
	}
	var proj engineProject
	if err := s.Creative.EngineJSON(ctx, "/api/clips/"+clipID+"/project", &proj); err != nil {
		return shorts.Report{}, shorts.Features{}, nil, err
	}
	f := featuresFrom(feats, &proj)
	if t := strings.TrimSpace(proj.Clip.Title); t != "" {
		if sc, err := s.Audit.Preview(ctx, audit.Draft{CreatorID: creatorID, Title: &t}); err == nil && sc.Title.Score > 0 {
			ts := sc.Title.Score
			f.TitleScore = &ts
		}
	}
	return shorts.Score(f, review), f, &proj, nil
}

func ratingOf(rep shorts.Report, version string) *model.ClipRating {
	r := &model.ClipRating{Score: rep.Overall, Band: rep.Band, Platforms: map[string]float64{}, Measured: rep.Measured,
		AI: rep.AI, Disputed: rep.Disputed, Fixes: len(rep.Fixes), At: time.Now().UTC()}
	for _, p := range rep.Platforms {
		r.Platforms[p.Platform] = p.Score
	}
	if v, err := strconv.Atoi(version); err == nil {
		r.Version = v
	}
	if rep.Review != nil {
		r.Review, _ = json.Marshal(rep.Review)
	}
	return r
}

func storedReview(c model.Clip, version string) *shorts.AIReview {
	if c.Rating == nil || len(c.Rating.Review) == 0 {
		return nil
	}
	if v, err := strconv.Atoi(version); err == nil && c.Rating.Version != 0 && c.Rating.Version != v {
		return nil // the review belongs to an older version
	}
	var r shorts.AIReview
	if json.Unmarshal(c.Rating.Review, &r) != nil {
		return nil
	}
	return &r
}

// GET /api/clips/rating/{clipId}
func (s *Server) clipRating(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("clipId")
	if !clipIDRe.MatchString(id) {
		writeErr(w, http.StatusNotFound, "unknown clip")
		return
	}
	ctx := r.Context()
	job, k := s.findClip(ctx, id)
	var review *shorts.AIReview
	var creatorID int64
	if job != nil {
		creatorID = job.CreatorID
	}
	// The stored review applies only to the version it was made for.
	var proj engineProject
	if err := s.Creative.EngineJSON(ctx, "/api/clips/"+id+"/project", &proj); err == nil && job != nil {
		review = storedReview(job.Clips[k], proj.Clip.CurrentVersion.String())
	}
	rep, f, p, err := s.rateClip(ctx, id, review, creatorID)
	if err != nil {
		if errors.Is(err, creative.ErrOffline) {
			writeErr(w, http.StatusServiceUnavailable, "%v", err)
			return
		}
		fail(w, err)
		return
	}
	if job != nil {
		job.Clips[k].Rating = ratingOf(rep, p.Clip.CurrentVersion.String())
		_ = s.Store.SaveClipJob(context.Background(), job)
	}
	ok(w, map[string]any{"report": rep, "features": f})
}

// POST /api/clips/review/{clipId}: AI review (vision) as a background job.
func (s *Server) clipReview(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("clipId")
	if !clipIDRe.MatchString(id) {
		writeErr(w, http.StatusNotFound, "unknown clip")
		return
	}
	var in struct {
		Target *model.AITarget `json:"target"`
	}
	_ = decode(r, &in)
	user := userName(r)
	job := s.Jobs.Start("ai", "AI review · Short "+id, model.Job{CreatedBy: user}, func(ctx context.Context, ctl *jobs.Ctl) (any, error) {
		return s.runClipReview(ctx, ctl, id, in.Target, user)
	})
	ok(w, job)
}

func (s *Server) shortsReviewTarget(ctx context.Context, want *model.AITarget) (model.AITarget, error) {
	if want != nil && want.Provider != "" {
		return *want, nil
	}
	for _, t := range s.defaultTargets(ctx, model.TaskShortsReview) {
		if s.AI.SupportsVision(t.Provider, t.Model) {
			return t, nil
		}
	}
	for _, p := range s.readyTextProviders(ctx) {
		if s.AI.SupportsVision(p.ID, p.DefaultModel) {
			return model.AITarget{Provider: p.ID, Model: p.DefaultModel}, nil
		}
	}
	return model.AITarget{}, errors.New("no AI provider that reads images is ready - connect one in the AI hub (Claude, Gemini, Groq with Qwen 3.8 ...)")
}

func (s *Server) runClipReview(ctx context.Context, ctl *jobs.Ctl, id string, want *model.AITarget, user string) (any, error) {
	ctl.Progress(0.05, "Reading the clip")
	var proj engineProject
	if err := s.Creative.EngineJSON(ctx, "/api/clips/"+id+"/project", &proj); err != nil {
		return nil, err
	}
	var feats map[string]any
	if err := s.Creative.EngineJSON(ctx, "/api/clips/"+id+"/features", &feats); err != nil {
		return nil, err
	}
	dur := 0.0
	if d := num(feats, "duration_sec"); d != nil {
		dur = *d
	}
	// Transcript with times, as the viewer hears it.
	var tr strings.Builder
	line, lineStart := "", -1.0
	for _, wd := range proj.Captions.Words {
		text := firstNonEmpty(wd.Text, wd.Word)
		if lineStart < 0 {
			lineStart = wd.Start
		}
		line += " " + strings.TrimSpace(text)
		if strings.ContainsAny(text, ".!?;…") || wd.Start-lineStart > 6 {
			fmt.Fprintf(&tr, "[%.1f] %s\n", lineStart, strings.TrimSpace(line))
			line, lineStart = "", -1
		}
	}
	if strings.TrimSpace(line) != "" {
		fmt.Fprintf(&tr, "[%.1f] %s\n", lineStart, strings.TrimSpace(line))
	}
	// Four frames of the posted (captioned) version.
	ctl.Progress(0.2, "Taking frames")
	times := []float64{0, 1.5, dur / 2, dur - 1}
	var images [][]byte
	var used []float64
	for _, t := range times {
		if t < 0 || (dur > 0 && t > dur) {
			continue
		}
		resp, err := s.Creative.EngineGet(ctx, fmt.Sprintf("/api/clips/%s/frame.jpg?t=%.2f&width=540", id, t))
		if err != nil {
			continue
		}
		b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		if err == nil && len(b) > 0 {
			images = append(images, b)
			used = append(used, t)
		}
	}
	target, err := s.shortsReviewTarget(ctx, want)
	if err != nil {
		return nil, err
	}
	if !s.AI.SupportsVision(target.Provider, target.Model) {
		images, used = nil, nil
	}
	ctl.Progress(0.35, "AI review with "+target.Provider)
	sys, prompt := shorts.ReviewPrompt(proj.Clip.Title, tr.String(), dur, used, "captioned")
	resp, err := s.AI.Complete(ctx, ai.Request{Provider: target.Provider, Model: target.Model, System: sys, Prompt: prompt,
		Images: images, JSON: true, Task: model.TaskShortsReview, User: user})
	if err != nil {
		return nil, err
	}
	review, err := shorts.ParseReview(resp.Text, len(images))
	if err != nil {
		return nil, err
	}
	review.Provider, review.Model = resp.Provider, resp.Model
	ctl.Progress(0.85, "Scoring")
	job, k := s.findClip(ctx, id)
	var creatorID int64
	if job != nil {
		creatorID = job.CreatorID
	}
	rep, _, p, err := s.rateClip(ctx, id, review, creatorID)
	if err != nil {
		return nil, err
	}
	if job != nil {
		job.Clips[k].Rating = ratingOf(rep, p.Clip.CurrentVersion.String())
		_ = s.Store.SaveClipJob(context.Background(), job)
		s.Hub.Publish(jobs.Event{Type: "clips", Data: map[string]any{"id": job.ID}})
	}
	return map[string]any{"clipId": id, "score": rep.Overall, "band": rep.Band}, nil
}

// rateNewClips gives every clip of a finished built-in job its measured rating.
func (s *Server) rateNewClips(ctx context.Context, cj *model.ClipJob) {
	if cj.Engine != creative.EngineBuiltin {
		return
	}
	changed := false
	for i := range cj.Clips {
		rep, _, p, err := s.rateClip(ctx, cj.Clips[i].ID, nil, cj.CreatorID)
		if err != nil {
			log.Printf("rate clip %s: %v", cj.Clips[i].ID, err)
			continue
		}
		cj.Clips[i].Rating = ratingOf(rep, p.Clip.CurrentVersion.String())
		changed = true
	}
	if changed {
		_ = s.Store.SaveClipJob(context.Background(), cj)
	}
}

func (s *Server) shortsMethodology(w http.ResponseWriter, r *http.Request) {
	ok(w, shorts.Methodology())
}

// ---------------------------------------------------------------------------
// Delivery: one ZIP for the creator, with an offline page
// ---------------------------------------------------------------------------

// GET /api/clips/jobs/{id}/delivery.zip?clips=1,2&lang=el
func (s *Server) clipDelivery(w http.ResponseWriter, r *http.Request) {
	cj, err := s.Store.GetClipJob(r.Context(), r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	if cj.Engine != creative.EngineBuiltin {
		writeErr(w, http.StatusBadRequest, "delivery packages need the built-in clip engine")
		return
	}
	want := map[string]bool{}
	for _, c := range strings.Split(r.URL.Query().Get("clips"), ",") {
		if c = strings.TrimSpace(c); c != "" {
			want[c] = true
		}
	}
	el := r.URL.Query().Get("lang") != "en"
	var clips []model.Clip
	for _, c := range cj.Clips {
		if len(want) == 0 || want[c.ID] {
			clips = append(clips, c)
		}
	}
	if len(clips) == 0 {
		writeErr(w, http.StatusBadRequest, "no clips selected")
		return
	}
	name := "shorts"
	if cj.CreatorID != 0 {
		if c, err := s.Store.GetCreator(r.Context(), cj.CreatorID); err == nil {
			name = slugify(c.Title) + "-shorts"
		}
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.zip"`, name))
	zw := zip.NewWriter(w)
	defer zw.Close()
	var items []deliveryItem
	for i, c := range clips {
		folder := fmt.Sprintf("%02d-%s", i+1, slugify(firstNonEmpty(c.Title, "short-"+c.ID)))
		resp, err := s.Creative.EngineGet(r.Context(), "/api/clips/"+c.ID+"/package.zip")
		if err != nil {
			log.Printf("delivery: clip %s: %v", c.ID, err)
			continue
		}
		files, err := copyPackage(zw, folder, resp.Body)
		resp.Body.Close()
		if err != nil {
			log.Printf("delivery: clip %s: %v", c.ID, err)
			continue
		}
		items = append(items, deliveryItem{Clip: c, Folder: folder, Files: files})
	}
	if f, err := zw.Create("index.html"); err == nil {
		_, _ = io.WriteString(f, deliveryPage(items, el))
	}
}

type deliveryItem struct {
	Clip   model.Clip
	Folder string
	Files  map[string]bool
}

// copyPackage copies an engine package.zip into folder/ of the delivery zip.
func copyPackage(zw *zip.Writer, folder string, body io.Reader) (map[string]bool, error) {
	data, err := io.ReadAll(io.LimitReader(body, 2<<30))
	if err != nil {
		return nil, err
	}
	zr, err := zip.NewReader(bytesReaderAt(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	files := map[string]bool{}
	for _, f := range zr.File {
		base := f.Name[strings.LastIndex(f.Name, "/")+1:]
		if base == "" || strings.Contains(base, "..") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		out, err := zw.CreateHeader(&zip.FileHeader{Name: folder + "/" + base, Method: zip.Store, Modified: time.Now()})
		if err == nil {
			_, err = io.Copy(out, rc)
		}
		rc.Close()
		if err != nil {
			return nil, err
		}
		files[base] = true
	}
	return files, nil
}

type bytesReaderAtT []byte

func (b bytesReaderAtT) ReadAt(p []byte, off int64) (int, error) {
	if off >= int64(len(b)) {
		return 0, io.EOF
	}
	n := copy(p, b[off:])
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}

func bytesReaderAt(b []byte) io.ReaderAt { return bytesReaderAtT(b) }

var slugRe = regexp.MustCompile(`[^\p{L}\p{N}]+`)

func slugify(s string) string {
	s = strings.Trim(slugRe.ReplaceAllString(strings.ToLower(s), "-"), "-")
	if r := []rune(s); len(r) > 48 {
		s = strings.Trim(string(r[:48]), "-")
	}
	if s == "" {
		s = "short"
	}
	return s
}

func deliveryPage(items []deliveryItem, el bool) string {
	t := func(gr, en string) string {
		if el {
			return gr
		}
		return en
	}
	var b strings.Builder
	b.WriteString(`<!doctype html><html lang="` + t("el", "en") + `"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">`)
	b.WriteString(`<title>` + t("Τα Shorts σου", "Your Shorts") + `</title><style>
body{font:15px/1.5 system-ui,sans-serif;margin:0;background:#0f0f12;color:#ececf1}main{max-width:1100px;margin:0 auto;padding:32px 20px}
h1{font-size:26px;margin:0 0 4px}p.sub{color:#9a9aa6;margin:0 0 28px}.grid{display:grid;grid-template-columns:repeat(auto-fill,minmax(300px,1fr));gap:22px}
.card{background:#17171c;border:1px solid #2a2a33;border-radius:16px;overflow:hidden}video{width:100%;aspect-ratio:9/16;background:#000;display:block}
.body{padding:14px 16px 18px}h2{font-size:16px;margin:0 0 6px}.meta{color:#b4b4c0;font-size:13px;white-space:pre-wrap}.tags{color:#8fb8ff;font-size:13px;margin-top:6px}
.score{display:inline-block;font-weight:700;border-radius:8px;padding:2px 8px;background:#23232b;margin-bottom:8px}.dl a{display:inline-block;margin:8px 8px 0 0;padding:7px 12px;border-radius:9px;background:#26262f;color:#fff;text-decoration:none;font-size:13px}
.dl a.main{background:#7c5cff}</style><main>`)
	b.WriteString(`<h1>` + t("Τα Shorts σου είναι έτοιμα", "Your Shorts are ready") + `</h1><p class="sub">` +
		t("Κάθε Short έχει δύο εκδόσεις: με υπότιτλους (έτοιμο για ανέβασμα) και καθαρή χωρίς κείμενο, για να βάλεις δικούς σου τίτλους στο YouTube Studio, CapCut ή Instagram. Το αρχείο .srt είναι οι υπότιτλοι ξεχωριστά.",
			"Every Short comes in two versions: with captions (ready to post) and clean without text, so you can add your own titles in YouTube Studio, CapCut or Instagram. The .srt file has the captions on their own.") + `</p><div class="grid">`)
	for _, it := range items {
		c := it.Clip
		e := func(s string) string { return html.EscapeString(s) }
		b.WriteString(`<div class="card"><video controls preload="metadata" src="` + e(it.Folder) + `/captioned.mp4"` +
			func() string {
				if it.Files["thumb.jpg"] {
					return ` poster="` + e(it.Folder) + `/thumb.jpg"`
				}
				return ""
			}() + `></video><div class="body">`)
		if c.Rating != nil {
			fmt.Fprintf(&b, `<div class="score">%s %.1f / 10</div>`, t("Βαθμολογία viral", "Viral score"), c.Rating.Score)
		}
		b.WriteString(`<h2>` + e(c.Title) + `</h2>`)
		if c.Description != "" {
			b.WriteString(`<div class="meta">` + e(c.Description) + `</div>`)
		}
		if len(c.Tags) > 0 {
			var hs []string
			for _, tg := range c.Tags {
				hs = append(hs, "#"+strings.ReplaceAll(tg, " ", ""))
			}
			b.WriteString(`<div class="tags">` + e(strings.Join(hs, " ")) + `</div>`)
		}
		b.WriteString(`<div class="dl">`)
		links := []struct{ file, label, cls string }{
			{"captioned.mp4", t("Με υπότιτλους", "With captions"), "main"},
			{"clean.mp4", t("Καθαρό (χωρίς κείμενο)", "Clean (no text)"), ""},
			{"captions.srt", t("Υπότιτλοι .srt", "Captions .srt"), ""},
			{"metadata.txt", t("Τίτλος & περιγραφή", "Title & description"), ""},
		}
		for _, l := range links {
			if it.Files[l.file] {
				b.WriteString(`<a class="` + l.cls + `" href="` + e(it.Folder+"/"+l.file) + `" download>` + l.label + `</a>`)
			}
		}
		b.WriteString(`</div></div></div>`)
	}
	b.WriteString(`</div></main></html>`)
	return b.String()
}
