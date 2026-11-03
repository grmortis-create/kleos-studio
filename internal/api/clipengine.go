package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"kleos/internal/ai"
	"kleos/internal/clipengine"
	"kleos/internal/jobs"
	"kleos/internal/model"
)

// ---------------------------------------------------------------------------
// Built-in clip engine (Settings → Services, Shorts page)
// ---------------------------------------------------------------------------

func (s *Server) clipEngineStatus(w http.ResponseWriter, r *http.Request) {
	if s.ClipEngine == nil {
		ok(w, clipengine.Status{})
		return
	}
	st := s.ClipEngine.Status()
	if !s.admin(r) {
		st.Dir = "" // the folder path is for admins
	}
	ok(w, st)
}

func (s *Server) admin(r *http.Request) bool {
	return roleAllows(userOf(r).Role, admin)
}

func (s *Server) installClipEngine(w http.ResponseWriter, r *http.Request) {
	if s.ClipEngine == nil {
		writeErr(w, http.StatusNotImplemented, "the built-in clip engine is not in this build")
		return
	}
	var in clipengine.InstallOptions
	_ = decode(r, &in)
	if !clipengine.Supported() {
		writeErr(w, http.StatusBadRequest, "the built-in clip engine does not run on this computer")
		return
	}
	for _, j := range s.Jobs.Active() {
		if j.Type == "clipengine" {
			writeErr(w, http.StatusConflict, "the clip engine is already being installed")
			return
		}
	}
	user := userName(r)
	job := s.Jobs.Start("clipengine", "Install the clip engine", model.Job{CreatedBy: user}, func(ctx context.Context, ctl *jobs.Ctl) (any, error) {
		if err := s.ClipEngine.Install(ctx, in, ctl.Progress); err != nil {
			return nil, err
		}
		ctl.Progress(1, "Starting the clip engine")
		if err := s.ClipEngine.Start(ctx); err != nil {
			return nil, fmt.Errorf("installed, but the first start failed: %w", err)
		}
		s.activityAs(user, "clipengine.installed", "Installed the built-in clip engine "+s.ClipEngine.Version(), 0, "")
		return s.ClipEngine.Status(), nil
	})
	ok(w, job)
}

func (s *Server) startClipEngine(w http.ResponseWriter, r *http.Request) {
	if s.ClipEngine == nil || !s.ClipEngine.Installed() {
		writeErr(w, http.StatusBadRequest, "install the clip engine first")
		return
	}
	s.ClipEngine.Kick()
	ok(w, s.ClipEngine.Status())
}

func (s *Server) stopClipEngine(w http.ResponseWriter, r *http.Request) {
	if s.ClipEngine != nil {
		s.ClipEngine.Stop()
		ok(w, s.ClipEngine.Status())
		return
	}
	ok(w, clipengine.Status{})
}

func (s *Server) removeClipEngine(w http.ResponseWriter, r *http.Request) {
	if s.ClipEngine == nil {
		ok(w, clipengine.Status{})
		return
	}
	var in struct {
		KeepClips *bool `json:"keepClips"`
	}
	_ = decode(r, &in)
	keep := in.KeepClips == nil || *in.KeepClips
	if err := s.ClipEngine.Remove(keep); err != nil {
		writeErr(w, http.StatusConflict, "%v", err)
		return
	}
	s.activity(r, "clipengine.removed", "Removed the built-in clip engine", 0, "")
	ok(w, s.ClipEngine.Status())
}

func (s *Server) clipEngineLog(w http.ResponseWriter, r *http.Request) {
	if s.ClipEngine == nil {
		ok(w, map[string]string{})
		return
	}
	ok(w, s.ClipEngine.LogTail(queryInt(r, "lines", 200)))
}

// ---------------------------------------------------------------------------
// LLM bridge: the clip engine asks the studio's AI (any provider set up in
// the AI hub, also the CLIs) to plan clips and check cuts.
// ---------------------------------------------------------------------------

type bridgeReq struct {
	Task      string `json:"task"`
	System    string `json:"system"`
	Prompt    string `json:"prompt"`
	JSON      bool   `json:"json"`
	MaxTokens int    `json:"maxTokens"`
}

func (s *Server) internalLLM(w http.ResponseWriter, r *http.Request) {
	// Only the engine on this machine, with the token of its current run.
	tok := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	if !localRequest(r) || s.ClipEngine == nil || !s.ClipEngine.CheckToken(tok) {
		writeErr(w, http.StatusUnauthorized, "not allowed")
		return
	}
	var in bridgeReq
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	if strings.TrimSpace(in.Prompt) == "" {
		writeErr(w, http.StatusBadRequest, "prompt is empty")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 290*time.Second)
	defer cancel()
	targets := s.bridgeTargets(ctx)
	if len(targets) == 0 {
		writeErr(w, http.StatusServiceUnavailable, "no AI provider is ready: set up one in ViewForge → AI hub")
		return
	}
	task := "clips"
	if t := strings.TrimSpace(in.Task); t != "" {
		task = "clips." + t
	}
	var errs []string
	for _, t := range targets {
		resp, err := s.AI.Complete(ctx, ai.Request{Provider: t.Provider, Model: t.Model, System: in.System, Prompt: in.Prompt,
			JSON: in.JSON, MaxTokens: in.MaxTokens, Task: task, User: "clip engine"})
		if err == nil && strings.TrimSpace(resp.Text) != "" {
			ok(w, map[string]any{"text": resp.Text, "provider": resp.Provider, "model": resp.Model})
			return
		}
		if err == nil {
			err = errors.New("empty answer")
		}
		errs = append(errs, t.Provider+": "+trimRunes(err.Error(), 160))
		if ctx.Err() != nil {
			break
		}
	}
	writeErr(w, http.StatusBadGateway, "no AI answered (%s)", strings.Join(errs, "; "))
}

// bridgeTargets: the routing for "clips" first, then every other ready text
// provider as a fallback.
func (s *Server) bridgeTargets(ctx context.Context) []model.AITarget {
	out := s.defaultTargets(ctx, model.TaskClips)
	seen := map[string]bool{}
	for _, t := range out {
		seen[t.Provider] = true
	}
	for _, p := range s.readyTextProviders(ctx) {
		if !seen[p.ID] && isTextCapable(p) {
			seen[p.ID] = true
			out = append(out, model.AITarget{Provider: p.ID, Model: p.DefaultModel})
		}
	}
	if len(out) > 4 {
		out = out[:4]
	}
	return out
}

func isTextCapable(p model.AIProvider) bool {
	if p.Kind == "image" {
		return false
	}
	if len(p.Capabilities) == 0 {
		return p.Kind != "local"
	}
	for _, c := range p.Capabilities {
		if c == "text" {
			return true
		}
	}
	return false
}
