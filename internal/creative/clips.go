package creative

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"kleos/internal/model"
)

// External clip system ("YouTube Automation Studio", FastAPI, no auth).
// Verified protocol (October 2026):
//
//	GET  /api/health        -> {"ok":true,"app":"YouTube Automation Studio","ts":"..."}
//	GET  /api/clips/engine  -> {available, reason, mode, caption_presets:[{id,name,description,preview_colors}],
//	                            layouts:[{id,name,description}], defaults:{caption_preset,layout,pacing,title_card}, whisper:{...}}
//	POST /api/clips/fetch   -> {"job_id": N}
//	GET  /api/jobs/{N}      -> {job:{id,type,status: queued|running|succeeded|failed|cancelled, progress 0-1,
//	                            current_stage, params, result:{clips:[ids], count, engine, ...}, error, created_at,
//	                            started_at, finished_at}, events:[{ts,stage,level,message,data}]}
//	GET  /api/clips?limit=N -> [clip]; GET /api/clips/{id} -> clip {id,title,caption,hashtags,start_sec,end_sec,
//	                            score 0-100,status,aspect,out_path,meta,...}
//	GET  /api/clips/{id}/file (video/mp4), GET /api/clips/{id}/thumb (image/jpeg)
//
// Clip engines.
const (
	EngineBuiltin  = "builtin"  // the clip engine inside ViewForge (package clipengine)
	EngineExternal = "external" // YouTube Automation Studio at ClipsURL
)

// BuiltinEngine is the clip engine that ships inside ViewForge.
type BuiltinEngine interface {
	Installed() bool
	URL() string // "" when it does not run
	EnsureRunning(ctx context.Context) (string, error)
	Kick() // start in the background
}

type clipEndpoint struct {
	engine string
	base   string
}

func (e clipEndpoint) name() string {
	if e.engine == EngineBuiltin {
		return "built-in clip engine"
	}
	return "clip system"
}

// ActiveEngine is the engine that new clip jobs use.
func (s *Service) ActiveEngine() string { return activeEngine(s.conf()) }

func activeEngine(cfg Config) string {
	switch cfg.ClipsMode {
	case EngineBuiltin, EngineExternal:
		return cfg.ClipsMode
	}
	if cfg.Builtin != nil && cfg.Builtin.Installed() {
		return EngineBuiltin
	}
	return EngineExternal
}

// endpoint resolves an engine ("" = the active one). With start, a stopped
// built-in engine is started.
func endpoint(ctx context.Context, cfg Config, engine string, start bool) (clipEndpoint, error) {
	if engine == "" {
		engine = activeEngine(cfg)
	}
	if engine != EngineBuiltin {
		return clipEndpoint{engine: EngineExternal, base: cfg.ClipsURL}, nil
	}
	ep := clipEndpoint{engine: EngineBuiltin}
	if cfg.Builtin == nil {
		return ep, fmt.Errorf("%w: the built-in clip engine is not in this build", ErrOffline)
	}
	if u := cfg.Builtin.URL(); u != "" {
		ep.base = u
		return ep, nil
	}
	if !cfg.Builtin.Installed() {
		return ep, fmt.Errorf("%w: the built-in clip engine is not installed - install it in Settings → Services", ErrOffline)
	}
	if !start {
		cfg.Builtin.Kick()
		return ep, fmt.Errorf("%w: the built-in clip engine is starting", ErrOffline)
	}
	u, err := cfg.Builtin.EnsureRunning(ctx)
	if err != nil {
		return ep, fmt.Errorf("%w: %v", ErrOffline, err)
	}
	ep.base = u
	return ep, nil
}

const (
	clipsTimeout     = 10 * time.Second
	clipsFetchers    = 4
	clipsHeaderLimit = 20 * time.Second
)

// ClipsStatus describes the external clip system.
type ClipsStatus struct {
	Online          bool     `json:"online"`
	URL             string   `json:"url"`
	App             string   `json:"app,omitempty"`
	EngineAvailable bool     `json:"engineAvailable"`
	Reason          string   `json:"reason,omitempty"`
	CaptionPresets  []string `json:"captionPresets"`
	Layouts         []string `json:"layouts"`
	Error           string   `json:"error,omitempty"`
	// Additions beyond the contract stub.
	Mode          string         `json:"mode,omitempty"` // engine mode, e.g. "smart"
	PresetDetails []ClipOption   `json:"presetDetails,omitempty"`
	LayoutDetails []ClipOption   `json:"layoutDetails,omitempty"`
	Defaults      map[string]any `json:"defaults,omitempty"` // caption_preset, layout, pacing, title_card
	// Engine is the engine that new clip jobs use: builtin | external.
	Engine           string `json:"engine"`
	BuiltinInstalled bool   `json:"builtinInstalled"`
	EngineVersion    string `json:"engineVersion,omitempty"`
}

// ClipOption is a caption preset or layout offered by the clip engine.
type ClipOption struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Description string            `json:"description,omitempty"`
	Colors      map[string]string `json:"colors,omitempty"`
}

type clipsEngine struct {
	Available      bool              `json:"available"`
	Reason         string            `json:"reason"`
	Mode           string            `json:"mode"`
	CaptionPresets []json.RawMessage `json:"caption_presets"`
	Layouts        []json.RawMessage `json:"layouts"`
	Defaults       map[string]any    `json:"defaults"`
}

// parseClipOptions accepts [{id,name,...}] or ["id", ...].
func parseClipOptions(raw []json.RawMessage) ([]string, []ClipOption) {
	ids := []string{}
	var opts []ClipOption
	for _, r := range raw {
		var s string
		if json.Unmarshal(r, &s) == nil {
			ids = append(ids, s)
			opts = append(opts, ClipOption{ID: s, Name: s})
			continue
		}
		var o struct {
			ID            string            `json:"id"`
			Name          string            `json:"name"`
			Description   string            `json:"description"`
			PreviewColors map[string]string `json:"preview_colors"`
		}
		if json.Unmarshal(r, &o) == nil && o.ID != "" {
			ids = append(ids, o.ID)
			opts = append(opts, ClipOption{ID: o.ID, Name: firstNonEmpty(o.Name, o.ID), Description: o.Description, Colors: o.PreviewColors})
		}
	}
	return ids, opts
}

// ClipsStatus checks the clip system.
func (s *Service) ClipsStatus(ctx context.Context) ClipsStatus {
	cfg := s.conf()
	st := ClipsStatus{URL: cfg.ClipsURL, CaptionPresets: []string{}, Layouts: []string{}, Engine: activeEngine(cfg)}
	if cfg.Builtin != nil {
		st.BuiltinInstalled = cfg.Builtin.Installed()
	}
	ep, err := endpoint(ctx, cfg, "", false)
	if err != nil {
		st.Error = err.Error()
		return st
	}
	st.URL = ep.base
	ctx, cancel := context.WithTimeout(ctx, statusTimeout)
	defer cancel()
	var health struct {
		OK      bool   `json:"ok"`
		App     string `json:"app"`
		Version string `json:"version"`
	}
	if err := getJSON(ctx, cfg.HTTP, ep.base+"/api/health", &health); err != nil {
		st.Error = offlineErr(ep.name(), ep.base, err).Error()
		return st
	}
	st.Online = health.OK
	st.App = health.App
	st.EngineVersion = health.Version
	var eng clipsEngine
	if err := getJSON(ctx, cfg.HTTP, ep.base+"/api/clips/engine", &eng); err != nil {
		st.Error = "engine: " + err.Error()
		return st
	}
	st.EngineAvailable = eng.Available
	st.Reason = eng.Reason
	st.Mode = eng.Mode
	st.Defaults = eng.Defaults
	st.CaptionPresets, st.PresetDetails = parseClipOptions(eng.CaptionPresets)
	st.Layouts, st.LayoutDetails = parseClipOptions(eng.Layouts)
	return st
}

// ClipRequest asks the clip system for Shorts from a long video.
type ClipRequest struct {
	URL           string   `json:"url"`
	Count         int      `json:"count"`
	Aspect        string   `json:"aspect"` // 9:16
	Layout        string   `json:"layout"`
	Pacing        string   `json:"pacing"`
	CaptionPreset string   `json:"captionPreset"`
	TitleCard     bool     `json:"titleCard"`
	Instructions  string   `json:"instructions"`
	Keyterms      []string `json:"keyterms"`
	Fast          bool     `json:"fast"`
}

// clipFetchBody builds the POST /api/clips/fetch payload.
func clipFetchBody(req ClipRequest) (map[string]any, error) {
	u, err := url.Parse(strings.TrimSpace(req.URL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("creative: clip source must be an http(s) video URL, got %q", req.URL)
	}
	count := req.Count
	if count <= 0 {
		count = 5
	}
	if count > 20 {
		count = 20
	}
	body := map[string]any{
		"url":            u.String(),
		"count":          count,
		"aspect":         firstNonEmpty(req.Aspect, "9:16"),
		"layout":         firstNonEmpty(req.Layout, "auto"),
		"pacing":         firstNonEmpty(req.Pacing, "tight"),
		"caption_preset": firstNonEmpty(req.CaptionPreset, "pop"),
		"title_card":     req.TitleCard,
		"auto":           true,
		"fast":           req.Fast,
	}
	if in := strings.TrimSpace(req.Instructions); in != "" {
		body["clip_request"] = in
	}
	var terms []string
	for _, k := range req.Keyterms {
		if k = strings.TrimSpace(k); k != "" {
			terms = append(terms, k)
		}
	}
	if len(terms) > 0 {
		body["keyterms"] = terms
	}
	return body, nil
}

// StartClips submits a clip job to the active engine and returns the
// external job id.
func (s *Service) StartClips(ctx context.Context, req ClipRequest) (string, error) {
	id, _, err := s.StartClipsOn(ctx, "", req)
	return id, err
}

// StartClipsOn submits a clip job to engine ("" = the active one) and returns
// the external job id and the engine that runs it.
func (s *Service) StartClipsOn(ctx context.Context, engine string, req ClipRequest) (string, string, error) {
	cfg := s.conf()
	body, err := clipFetchBody(req)
	if err != nil {
		return "", "", err
	}
	ep, err := endpoint(ctx, cfg, engine, true)
	if err != nil {
		return "", ep.engine, err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var resp struct {
		JobID json.Number `json:"job_id"`
	}
	if err := postJSON(ctx, cfg.HTTP, ep.base+"/api/clips/fetch", body, &resp, nil); err != nil {
		return "", ep.engine, clipsErr(ep, err)
	}
	if resp.JobID == "" {
		return "", ep.engine, errors.New("creative: clip system returned no job_id")
	}
	return resp.JobID.String(), ep.engine, nil
}

// clipsErr turns FastAPI errors ({"detail": ...}) into readable errors.
func clipsErr(ep clipEndpoint, err error) error {
	var he *httpError
	if errors.As(err, &he) {
		var d struct {
			Detail any `json:"detail"`
		}
		msg := he.Body
		if json.Unmarshal([]byte(he.Body), &d) == nil && d.Detail != nil {
			if s, ok := d.Detail.(string); ok {
				msg = s
			} else if b, err := json.Marshal(d.Detail); err == nil {
				msg = truncate(string(b), 300)
			}
		}
		if he.Status == http.StatusNotFound {
			return fmt.Errorf("%w: %s", ErrNotFound, msg)
		}
		return fmt.Errorf("creative: %s: HTTP %d: %s", ep.name(), he.Status, msg)
	}
	return offlineErr(ep.name(), ep.base, err)
}

// clipJobEnvelope is GET /api/jobs/{id}.
type clipJobEnvelope struct {
	Job    json.RawMessage `json:"job"`
	Events []struct {
		Stage   string `json:"stage"`
		Level   string `json:"level"`
		Message string `json:"message"`
	} `json:"events"`
}

type clipJobRecord struct {
	ID           json.Number     `json:"id"`
	Type         string          `json:"type"`
	Status       string          `json:"status"`
	Progress     float64         `json:"progress"`
	CurrentStage string          `json:"current_stage"`
	Params       map[string]any  `json:"params"`
	Result       json.RawMessage `json:"result"`
	Error        *string         `json:"error"`
	CreatedAt    string          `json:"created_at"`
	StartedAt    *string         `json:"started_at"`
	FinishedAt   *string         `json:"finished_at"`
}

// MapClipStatus maps a clip-system job status to model job statuses.
func MapClipStatus(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "queued", "pending", "waiting":
		return model.JobQueued
	case "succeeded", "success", "done", "completed":
		return model.JobDone
	case "failed", "error":
		return model.JobError
	case "cancelled", "canceled":
		return model.JobCanceled
	}
	return model.JobRunning
}

// parseClipIDs reads result.clips: [ids] or [{clip_id|id, ...}].
func parseClipIDs(result json.RawMessage) []string {
	var r struct {
		Clips []json.RawMessage `json:"clips"`
	}
	if len(result) == 0 || json.Unmarshal(result, &r) != nil {
		return nil
	}
	var ids []string
	seen := map[string]bool{}
	for _, c := range r.Clips {
		var n json.Number
		id := ""
		if json.Unmarshal(c, &n) == nil {
			id = n.String()
		} else {
			var o struct {
				ClipID json.Number `json:"clip_id"`
				ID     json.Number `json:"id"`
			}
			if json.Unmarshal(c, &o) == nil {
				id = firstNonEmpty(o.ClipID.String(), o.ID.String())
			}
		}
		if id != "" && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	return ids
}

// parseClipJob maps a /api/jobs/{id} response (without clip details).
func parseClipJob(raw []byte) (*model.ClipJob, []string, error) {
	var env clipJobEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, nil, fmt.Errorf("decode job: %w", err)
	}
	if len(env.Job) == 0 || string(env.Job) == "null" {
		return nil, nil, errors.New("decode job: missing job object")
	}
	var j clipJobRecord
	if err := json.Unmarshal(env.Job, &j); err != nil {
		return nil, nil, fmt.Errorf("decode job: %w", err)
	}
	job := &model.ClipJob{
		ExternalID: j.ID.String(),
		Status:     MapClipStatus(j.Status),
		Progress:   clamp01(j.Progress),
		Message:    j.CurrentStage,
		Clips:      []model.Clip{},
		Raw:        json.RawMessage(env.Job),
	}
	if src, ok := j.Params["url"].(string); ok {
		job.SourceURL = src
		job.VideoID = youTubeID(src)
	}
	for i := len(env.Events) - 1; i >= 0; i-- {
		if m := strings.TrimSpace(env.Events[i].Message); m != "" {
			job.Message = m
			break
		}
	}
	switch job.Status {
	case model.JobDone:
		job.Progress = 1
	case model.JobError:
		if j.Error != nil && strings.TrimSpace(*j.Error) != "" {
			job.Message = truncate(strings.SplitN(strings.TrimSpace(*j.Error), "\n", 2)[0], 300)
		}
	}
	job.CreatedAt = parseClipTime(j.CreatedAt)
	job.UpdatedAt = job.CreatedAt
	for _, t := range []*string{j.StartedAt, j.FinishedAt} {
		if t != nil {
			if v := parseClipTime(*t); v.After(job.UpdatedAt) {
				job.UpdatedAt = v
			}
		}
	}
	var ids []string
	if job.Status == model.JobDone {
		ids = parseClipIDs(j.Result)
	}
	return job, ids, nil
}

// ClipJobStatus polls a job of the active engine; when done, Clips is filled.
func (s *Service) ClipJobStatus(ctx context.Context, externalID string) (*model.ClipJob, error) {
	return s.ClipJobStatusOn(ctx, "", externalID)
}

// ClipJobStatusOn polls a job of engine ("" = the active one).
func (s *Service) ClipJobStatusOn(ctx context.Context, engine, externalID string) (*model.ClipJob, error) {
	cfg := s.conf()
	externalID = strings.TrimSpace(externalID)
	if !digitsRe.MatchString(externalID) {
		return nil, fmt.Errorf("%w: clip job %q", ErrNotFound, externalID)
	}
	ep, err := endpoint(ctx, cfg, engine, true)
	if err != nil {
		return nil, err
	}
	jctx, cancel := context.WithTimeout(ctx, clipsTimeout)
	raw, _, err := getBytes(jctx, cfg.HTTP, ep.base+"/api/jobs/"+externalID, maxJSONBytes)
	cancel()
	if err != nil {
		return nil, clipsErr(ep, err)
	}
	job, ids, err := parseClipJob(raw)
	if err != nil {
		return nil, fmt.Errorf("creative: %s: %w", ep.name(), err)
	}
	job.Engine = ep.engine
	if len(ids) > 0 {
		job.Clips = s.fetchClips(ctx, cfg, ep, ids)
	}
	return job, nil
}

// fetchClips loads clip details concurrently, keeping the order of ids.
func (s *Service) fetchClips(ctx context.Context, cfg Config, ep clipEndpoint, ids []string) []model.Clip {
	out := make([]model.Clip, len(ids))
	sem := make(chan struct{}, clipsFetchers)
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			c, err := s.getClip(ctx, cfg, ep, id)
			if err != nil {
				c = model.Clip{ID: id, Title: "Clip " + id, URL: clipFileURL(ep.engine, id, false), ThumbURL: clipFileURL(ep.engine, id, true)}
			}
			out[i] = c
		}()
	}
	wg.Wait()
	return out
}

// GetClip returns one clip of the active engine.
func (s *Service) GetClip(ctx context.Context, clipID string) (model.Clip, error) {
	return s.GetClipOn(ctx, "", clipID)
}

// GetClipOn returns one clip of engine ("" = the active one).
func (s *Service) GetClipOn(ctx context.Context, engine, clipID string) (model.Clip, error) {
	clipID = strings.TrimSpace(clipID)
	if !digitsRe.MatchString(clipID) {
		return model.Clip{}, fmt.Errorf("%w: clip %q", ErrNotFound, clipID)
	}
	cfg := s.conf()
	ep, err := endpoint(ctx, cfg, engine, true)
	if err != nil {
		return model.Clip{}, err
	}
	return s.getClip(ctx, cfg, ep, clipID)
}

func (s *Service) getClip(ctx context.Context, cfg Config, ep clipEndpoint, id string) (model.Clip, error) {
	ctx, cancel := context.WithTimeout(ctx, clipsTimeout)
	defer cancel()
	var rec clipRecord
	if err := getJSON(ctx, cfg.HTTP, ep.base+"/api/clips/"+id, &rec); err != nil {
		return model.Clip{}, clipsErr(ep, err)
	}
	return mapClip(rec, ep.engine), nil
}

// clipRecord is a clip of the clip system.
type clipRecord struct {
	ID       json.Number `json:"id"`
	Title    string      `json:"title"`
	Caption  string      `json:"caption"`
	Hashtags []string    `json:"hashtags"`
	StartSec float64     `json:"start_sec"`
	EndSec   float64     `json:"end_sec"`
	Score    *float64    `json:"score"`
	Status   string      `json:"status"`
	Aspect   string      `json:"aspect"`
	OutPath  string      `json:"out_path"`
	Meta     struct {
		// Fast runs cut a downloaded part of the video; offset is where the
		// part starts in the full video.
		Offset float64 `json:"offset"`
	} `json:"meta"`
}

// mapClip converts a clip record; Score stays on the 0-100 scale and the
// URLs point to our proxy (/api/clips/file/<id> and /thumb/<id>).
func mapClip(r clipRecord, engine string) model.Clip {
	id := r.ID.String()
	title := strings.TrimSpace(r.Title)
	if title == "" {
		title = strings.TrimSpace(strings.SplitN(r.Caption, "\n", 2)[0])
	}
	var tags []string
	for _, h := range r.Hashtags {
		if h = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(h), "#")); h != "" {
			tags = append(tags, h)
		}
	}
	c := model.Clip{
		ID:          id,
		Title:       title,
		Description: strings.TrimSpace(r.Caption),
		Tags:        tags,
		StartSec:    r.StartSec + r.Meta.Offset,
		EndSec:      r.EndSec + r.Meta.Offset,
		URL:         clipFileURL(engine, id, false),
		ThumbURL:    clipFileURL(engine, id, true),
	}
	if r.Score != nil {
		c.Score = *r.Score
	}
	return c
}

// clipFileURL: clips of the built-in engine carry ?engine=builtin (clip ids
// of the two engines overlap); URLs without it are clips of the external one.
func clipFileURL(engine, id string, thumb bool) string {
	u := "/api/clips/file/" + id
	if thumb {
		u = "/api/clips/thumb/" + id
	}
	if engine == EngineBuiltin {
		u += "?engine=" + EngineBuiltin
	}
	return u
}

// ListClips lists recent clips of the clip system.
func (s *Service) ListClips(ctx context.Context, limit int) ([]model.Clip, error) {
	cfg := s.conf()
	if limit <= 0 {
		limit = 50
	}
	if limit > 500 {
		limit = 500
	}
	ep, err := endpoint(ctx, cfg, "", true)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, clipsTimeout)
	defer cancel()
	var recs []clipRecord
	if err := getJSON(ctx, cfg.HTTP, ep.base+"/api/clips?limit="+strconv.Itoa(limit), &recs); err != nil {
		return nil, clipsErr(ep, err)
	}
	out := make([]model.Clip, 0, len(recs))
	for _, r := range recs {
		out = append(out, mapClip(r, ep.engine))
	}
	return out, nil
}

var digitsRe = regexp.MustCompile(`^[0-9]{1,18}$`)

// EngineGet reads a path of the built-in engine (e.g. "/api/clips/12/features").
// The caller closes the body.
func (s *Service) EngineGet(ctx context.Context, path string) (*http.Response, error) {
	cfg := s.conf()
	ep, err := endpoint(ctx, cfg, EngineBuiltin, true)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ep.base+path, nil)
	if err != nil {
		return nil, err
	}
	resp, err := cfg.HTTP.Do(req)
	if err != nil {
		return nil, offlineErr(ep.name(), ep.base, err)
	}
	if resp.StatusCode != http.StatusOK {
		b, _ := readLimited(resp.Body, 4096)
		resp.Body.Close()
		return nil, clipsErr(ep, &httpError{Status: resp.StatusCode, Body: truncate(string(b), 300)})
	}
	return resp, nil
}

// EngineJSON reads a JSON path of the built-in engine into out.
func (s *Service) EngineJSON(ctx context.Context, path string, out any) error {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	resp, err := s.EngineGet(ctx, path)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return json.NewDecoder(io.LimitReader(resp.Body, maxJSONBytes)).Decode(out)
}

// ClipFile streams a clip mp4 (or its thumbnail when thumb is true) of the
// active engine. The caller must close the returned reader.
func (s *Service) ClipFile(ctx context.Context, clipID string, thumb bool) (io.ReadCloser, string, error) {
	return s.ClipFileOn(ctx, "", clipID, thumb)
}

// ClipFileOn streams a clip file of engine ("" = the active one).
func (s *Service) ClipFileOn(ctx context.Context, engine, clipID string, thumb bool) (io.ReadCloser, string, error) {
	cfg := s.conf()
	clipID = strings.TrimSpace(clipID)
	if !digitsRe.MatchString(clipID) {
		return nil, "", fmt.Errorf("%w: clip %q", ErrNotFound, clipID)
	}
	ep, err := endpoint(ctx, cfg, engine, true)
	if err != nil {
		return nil, "", err
	}
	u := ep.base + "/api/clips/" + clipID + "/file"
	if thumb {
		u = ep.base + "/api/clips/" + clipID + "/thumb"
	}
	// The body is streamed, so only the wait for headers is time-limited.
	sctx, cancel := context.WithCancel(ctx)
	timer := time.AfterFunc(clipsHeaderLimit, cancel)
	req, err := http.NewRequestWithContext(sctx, http.MethodGet, u, nil)
	if err != nil {
		timer.Stop()
		cancel()
		return nil, "", err
	}
	resp, err := cfg.HTTP.Do(req)
	timer.Stop()
	if err != nil {
		cancel()
		return nil, "", offlineErr(ep.name(), ep.base, err)
	}
	if resp.StatusCode != http.StatusOK {
		b, _ := readLimited(resp.Body, 4096)
		resp.Body.Close()
		cancel()
		return nil, "", clipsErr(ep, &httpError{Status: resp.StatusCode, Body: truncate(string(b), 300)})
	}
	ct := resp.Header.Get("Content-Type")
	if ct == "" {
		ct = "video/mp4"
		if thumb {
			ct = "image/jpeg"
		}
	}
	return &cancelOnClose{ReadCloser: resp.Body, cancel: cancel}, ct, nil
}

type cancelOnClose struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (c *cancelOnClose) Close() error {
	err := c.ReadCloser.Close()
	c.cancel()
	return err
}

func clamp01(v float64) float64 {
	switch {
	case v < 0:
		return 0
	case v > 1:
		return 1
	}
	return v
}

// parseClipTime parses the clip system's naive local timestamps.
func parseClipTime(s string) time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t
	}
	for _, layout := range []string{"2006-01-02T15:04:05.999999999", "2006-01-02 15:04:05.999999999"} {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t
		}
	}
	return time.Time{}
}

var ytIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

// youTubeID extracts the video id of a YouTube URL ("" when not YouTube).
func youTubeID(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	host = strings.TrimPrefix(host, "m.")
	var id string
	switch host {
	case "youtu.be":
		id = strings.Trim(u.Path, "/")
	case "youtube.com", "music.youtube.com":
		if v := u.Query().Get("v"); v != "" {
			id = v
		} else {
			parts := strings.Split(strings.Trim(u.Path, "/"), "/")
			if len(parts) == 2 && (parts[0] == "shorts" || parts[0] == "live" || parts[0] == "embed") {
				id = parts[1]
			}
		}
	}
	if ytIDRe.MatchString(id) {
		return id
	}
	return ""
}
