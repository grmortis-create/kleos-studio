package creative

import (
	"context"
	"errors"
	"fmt"
	"time"

	"kleos/internal/model"
)

// Codex: thumbnails from the image tool of the OpenAI Codex CLI, on the
// ChatGPT plan of the signed-in user (internal/ai runs the CLI).

// CodexState is the detected Codex CLI.
type CodexState struct {
	Installed bool
	Detecting bool
	Version   string
	LoggedIn  *bool // nil = unknown
	Note      string
}

// CodexModel is the label of the images (Codex picks the image model).
const CodexModel = "codex"

func codexProvider(cfg Config) model.AIProvider {
	p := model.AIProvider{
		ID:           ProviderCodex,
		Name:         "Codex image",
		Vendor:       "OpenAI · ChatGPT plan",
		Kind:         model.KindImage,
		Description:  "Makes thumbnails with the image tool of the installed Codex CLI and your ChatGPT plan - no API key, no cost per image. About 1-2 minutes per image, one image at a time. Sign in once with `codex login`.",
		Enabled:      !cfg.disabled(ProviderCodex),
		DefaultModel: CodexModel,
		Models:       []string{CodexModel},
		Capabilities: []string{"image"},
		Free:         "Included in your ChatGPT plan (Plus, Pro, Business ...): no API key and no cost per image. The image limits of your plan apply.",
		DocsURL:      "https://developers.openai.com/codex/cli",
		KeyURL:       "https://developers.openai.com/codex/cli",
	}
	if cfg.CodexState == nil || cfg.CodexImages == nil {
		p.Status, p.StatusText = "not_installed", "Codex is not available in this build"
		return p
	}
	st := cfg.CodexState()
	p.Installed, p.Version = st.Installed, st.Version
	switch {
	case !p.Enabled:
		p.Status, p.StatusText = "disabled", "Disabled in settings"
	case st.Detecting:
		p.Status, p.StatusText = "not_installed", "Detecting..."
	case !st.Installed:
		p.Status, p.StatusText = "not_installed", "Install the Codex CLI (npm i -g @openai/codex), then run `codex login`"
	case st.LoggedIn != nil && !*st.LoggedIn:
		p.Status, p.StatusText = "error", "Not signed in: run `codex login` in a terminal"
	default:
		p.Status, p.StatusText = "ready", "Codex "+st.Version+" - uses your ChatGPT plan"
	}
	return p
}

func (s *Service) generateCodex(ctx context.Context, cfg Config, req ImageRequest, progress Progress) ([]model.GeneratedImage, error) {
	if cfg.CodexImages == nil {
		return nil, fmt.Errorf("%w: Codex is not available", ErrNotConfigured)
	}
	progress.report(0.05, fmt.Sprintf("Codex: making %d image(s), one at a time (about 1-2 minutes each)", req.Count))
	start := time.Now()
	raws, err := cfg.CodexImages(ctx, promptWithNegative(req.Prompt, req.NegativePrompt), req.Reference, req.Count, func(done, total int) {
		progress.report(0.05+0.9*float64(done)/float64(total), fmt.Sprintf("%d/%d image(s) done", done, total))
	})
	ev := model.AIUsageEvent{Provider: ProviderCodex, Model: CodexModel, User: req.User, Mode: "cli", LatencyMs: int(time.Since(start).Milliseconds())}
	if err != nil && len(raws) == 0 {
		ev.Error = err.Error()
		cfg.record(ev)
		return nil, err
	}
	ev.OK = true
	cfg.record(ev)
	var (
		imgs     []model.GeneratedImage
		firstErr error
	)
	for _, raw := range raws {
		g, err := saveThumbnail(cfg.MediaDir, raw, ProviderCodex, CodexModel, req.Prompt)
		if err != nil {
			firstErr = errors.Join(firstErr, err)
			continue
		}
		imgs = append(imgs, g)
	}
	if len(imgs) == 0 {
		return nil, firstErr
	}
	return imgs, nil
}
