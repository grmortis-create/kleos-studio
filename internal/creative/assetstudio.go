package creative

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"kleos/internal/model"
)

// Asset Studio protocol (local FastAPI server, default http://127.0.0.1:8777):
//
//	GET  /api/providers?stage=image2d -> [{id, name, stage, kind, requires_key, available, available_reason, cost_hint, params:[...]}]
//	POST /api/jobs {stage:"image2d", provider_id, params:{prompt,width,height,seed,...}, inputs:[local paths]} -> Job
//	GET  /api/jobs/{id} -> Job {id, status: queued|running|succeeded|failed|canceled, progress, step, error, error_hint, cost, outputs:[Asset]}
//	GET  /api/assets/{asset_id}/file -> the image bytes
const (
	assetStudioMaxRun  = 15 * time.Minute
	assetStudioWidth   = 1344 // SDXL-native 16:9, multiples of 64 as its providers require
	assetStudioHeight  = 768
	assetStudioWorkers = 2
)

// assetStudioPoll is how often a job is polled (a var for tests).
var assetStudioPoll = time.Second

// AssetStudioProvider is one image2d provider of the Asset Studio.
type AssetStudioProvider struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Stage           string `json:"stage"`
	Kind            string `json:"kind"` // local | api
	RequiresKey     bool   `json:"requires_key"`
	Available       bool   `json:"available"`
	AvailableReason string `json:"available_reason"`
	CostHint        string `json:"cost_hint"`
	Description     string `json:"description"`
}

// assetJob is the Job shape of the Asset Studio.
type assetJob struct {
	ID        string  `json:"id"`
	Status    string  `json:"status"`
	Progress  float64 `json:"progress"`
	Step      string  `json:"step"`
	Error     string  `json:"error"`
	ErrorHint string  `json:"error_hint"`
	Cost      float64 `json:"cost"`
	Outputs   []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		Type string `json:"type"`
		Path string `json:"path"`
	} `json:"outputs"`
}

// AssetStudioProviders lists the image2d providers of the Asset Studio
// (GET only, short timeout).
func (s *Service) AssetStudioProviders(ctx context.Context) ([]AssetStudioProvider, error) {
	cfg := s.conf()
	ctx, cancel := context.WithTimeout(ctx, statusTimeout)
	defer cancel()
	var list []AssetStudioProvider
	if err := getJSON(ctx, cfg.HTTP, cfg.AssetStudioURL+"/api/providers?stage=image2d", &list); err != nil {
		return nil, offlineErr("Asset Studio", cfg.AssetStudioURL, err)
	}
	out := list[:0]
	for _, p := range list {
		if p.Stage == "" || p.Stage == "image2d" {
			out = append(out, p)
		}
	}
	return out, nil
}

// defaultAssetProvider prefers a ready local model, then any ready provider.
func defaultAssetProvider(list []AssetStudioProvider) string {
	for _, pref := range []string{"diffusers", "comfyui", "comfyui-workflow", "openai-image", "nanobanana"} {
		for _, p := range list {
			if p.ID == pref && p.Available {
				return p.ID
			}
		}
	}
	for _, p := range list {
		if p.Available && p.ID != "placeholder-image" {
			return p.ID
		}
	}
	for _, p := range list {
		if p.Available {
			return p.ID
		}
	}
	return ""
}

func (s *Service) generateAssetStudio(ctx context.Context, cfg Config, req ImageRequest, progress Progress) ([]model.GeneratedImage, error) {
	provider := req.Model
	if provider == "" {
		list, err := s.AssetStudioProviders(ctx)
		if err != nil {
			return nil, err
		}
		if provider = defaultAssetProvider(list); provider == "" {
			return nil, errors.New("creative: no Asset Studio image provider is available")
		}
	}
	var inputs []string
	if len(req.Reference) > 0 {
		ref, cleanup, err := s.assetStudioReference(ctx, cfg, req.Reference)
		if err != nil {
			return nil, err
		}
		defer cleanup()
		inputs = []string{ref}
	}
	w, h := req.Width, req.Height
	if w == ThumbWidth && h == ThumbHeight {
		w, h = assetStudioWidth, assetStudioHeight
	}
	seed := req.Seed
	if seed <= 0 {
		seed = randomSeed() % 1_000_000_000
	}
	progress.report(0.05, fmt.Sprintf("Asset Studio %s: %d image(s)", provider, req.Count))

	var (
		mu       sync.Mutex
		imgs     []model.GeneratedImage
		firstErr error
		done     int
		wg       sync.WaitGroup
		sem      = make(chan struct{}, assetStudioWorkers)
	)
	for i := 0; i < req.Count; i++ {
		params := map[string]any{"prompt": req.Prompt, "width": w / 64 * 64, "height": h / 64 * 64, "seed": seed + int64(i)}
		if req.NegativePrompt != "" {
			params["negative"] = req.NegativePrompt
		}
		if provider == "openai-image" {
			params["size"] = "1536x1024" // its closest landscape option
		}
		for k, v := range req.Params {
			params[k] = v
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}
			g, err := s.assetStudioOne(ctx, cfg, provider, params, inputs, req, func(p float64, msg string) {
				mu.Lock() // also serializes calls into the caller's callback
				defer mu.Unlock()
				progress.report(0.05+0.9*(float64(done)+p)/float64(req.Count), msg)
			})
			mu.Lock()
			defer mu.Unlock()
			done++
			if err != nil {
				if firstErr == nil {
					firstErr = err
				}
				return
			}
			imgs = append(imgs, g)
		}()
	}
	wg.Wait()
	if len(imgs) == 0 {
		if firstErr == nil {
			firstErr = ctx.Err()
		}
		return nil, firstErr
	}
	return imgs, nil
}

// assetStudioOne submits one job, waits for it and saves the image.
func (s *Service) assetStudioOne(ctx context.Context, cfg Config, provider string, params map[string]any, inputs []string, req ImageRequest, progress Progress) (model.GeneratedImage, error) {
	ctx, cancel := context.WithTimeout(ctx, assetStudioMaxRun)
	defer cancel()
	start := time.Now()
	ev := model.AIUsageEvent{Provider: ProviderAssetStudio, Model: provider, User: req.User}
	finish := func(err error, cost float64) {
		ev.LatencyMs = int(time.Since(start).Milliseconds())
		ev.CostUSD = cost
		ev.OK = err == nil
		if err != nil {
			ev.Error = err.Error()
		}
		cfg.record(ev)
	}
	if inputs == nil {
		inputs = []string{}
	}
	body := map[string]any{"stage": "image2d", "provider_id": provider, "params": params, "inputs": inputs, "label": "kleos thumbnail", "tags": []string{"kleos"}}
	var job assetJob
	if err := postJSON(ctx, cfg.HTTP, cfg.AssetStudioURL+"/api/jobs", body, &job, nil); err != nil {
		err = offlineErr("Asset Studio", cfg.AssetStudioURL, err)
		finish(err, 0)
		return model.GeneratedImage{}, err
	}
	if job.ID == "" {
		err := errors.New("creative: Asset Studio returned no job id")
		finish(err, 0)
		return model.GeneratedImage{}, err
	}
	job, err := s.waitAssetJob(ctx, cfg, job, progress)
	if err != nil {
		finish(err, job.Cost)
		return model.GeneratedImage{}, err
	}
	raw, err := s.assetStudioOutput(ctx, cfg, job)
	if err == nil {
		var g model.GeneratedImage
		g, err = saveThumbnail(cfg.MediaDir, raw, ProviderAssetStudio, provider, req.Prompt)
		finish(err, job.Cost)
		return g, err
	}
	finish(err, job.Cost)
	return model.GeneratedImage{}, err
}

// waitAssetJob polls GET /api/jobs/{id} until the job ends.
func (s *Service) waitAssetJob(ctx context.Context, cfg Config, job assetJob, progress Progress) (assetJob, error) {
	t := time.NewTicker(assetStudioPoll)
	defer t.Stop()
	failures := 0
	for {
		switch strings.ToLower(job.Status) {
		case "succeeded", "done", "completed":
			return job, nil
		case "failed", "error":
			msg := firstNonEmpty(job.Error, "job failed")
			if job.ErrorHint != "" {
				msg += " (" + job.ErrorHint + ")"
			}
			return job, fmt.Errorf("creative: Asset Studio job %s: %s", job.ID, truncate(msg, 500))
		case "canceled", "cancelled":
			return job, fmt.Errorf("creative: Asset Studio job %s was canceled", job.ID)
		}
		progress.report(job.Progress, firstNonEmpty(job.Step, job.Status, "queued"))
		select {
		case <-ctx.Done():
			return job, fmt.Errorf("creative: Asset Studio job %s: %w", job.ID, ctx.Err())
		case <-t.C:
		}
		pctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		var next assetJob
		err := getJSON(pctx, cfg.HTTP, cfg.AssetStudioURL+"/api/jobs/"+url.PathEscape(job.ID), &next)
		cancel()
		if err != nil {
			failures++
			if failures >= 10 {
				return job, offlineErr("Asset Studio", cfg.AssetStudioURL, err)
			}
			continue
		}
		failures = 0
		job = next
	}
}

// assetStudioOutput downloads the first image output of a finished job.
func (s *Service) assetStudioOutput(ctx context.Context, cfg Config, job assetJob) ([]byte, error) {
	for _, o := range job.Outputs {
		if o.Type != "" && o.Type != "image" {
			continue
		}
		var lastErr error
		if o.ID != "" {
			dctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
			b, _, err := getBytes(dctx, cfg.HTTP, cfg.AssetStudioURL+"/api/assets/"+url.PathEscape(o.ID)+"/file", maxImageBytes)
			cancel()
			if err == nil {
				return b, nil
			}
			lastErr = err
		}
		// Same machine: read the file directly.
		if o.Path != "" && isLoopback(cfg.AssetStudioURL) {
			b, err := os.ReadFile(o.Path)
			if err == nil {
				return b, nil
			}
			lastErr = err
		}
		if lastErr != nil {
			return nil, fmt.Errorf("creative: Asset Studio output: %w", lastErr)
		}
	}
	return nil, fmt.Errorf("creative: Asset Studio job %s has no image output", job.ID)
}

// assetStudioReference makes a reference image available to a job: on this
// machine it is written to a temp file (jobs take local paths as inputs),
// otherwise it is uploaded with POST /api/uploads/image.
func (s *Service) assetStudioReference(ctx context.Context, cfg Config, ref []byte) (string, func(), error) {
	noop := func() {}
	if isLoopback(cfg.AssetStudioURL) {
		dir := filepath.Join(cfg.MediaDir, "tmp")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", noop, fmt.Errorf("creative: reference dir: %w", err)
		}
		p, err := filepath.Abs(filepath.Join(dir, "ref_"+randomID(6)+mediaExt(ref, ".png")))
		if err != nil {
			return "", noop, err
		}
		if err := writeFileAtomic(p, ref); err != nil {
			return "", noop, fmt.Errorf("creative: write reference: %w", err)
		}
		return p, func() { _ = os.Remove(p) }, nil
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", "reference"+mediaExt(ref, ".png"))
	if err != nil {
		return "", noop, err
	}
	if _, err := fw.Write(ref); err != nil {
		return "", noop, err
	}
	if err := mw.Close(); err != nil {
		return "", noop, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.AssetStudioURL+"/api/uploads/image", &buf)
	if err != nil {
		return "", noop, err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	var resp map[string]any
	if err := doJSON(cfg.HTTP, req, &resp); err != nil {
		return "", noop, offlineErr("Asset Studio upload", cfg.AssetStudioURL, err)
	}
	for _, k := range []string{"path", "file", "filename", "name"} {
		if v, ok := resp[k].(string); ok && v != "" {
			return v, noop, nil
		}
	}
	return "", noop, errors.New("creative: Asset Studio upload returned no path")
}
