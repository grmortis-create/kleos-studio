package creative

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"kleos/internal/model"
)

// Providers lists image / video generation providers with live status:
// openai-image, gemini-image, comfyui, asset-studio, codex-image. Local servers are probed
// in parallel with short timeouts, so the call stays fast when they are down.
func (s *Service) Providers(ctx context.Context) []model.AIProvider {
	cfg := s.conf()
	var (
		wg       sync.WaitGroup
		comfy    ComfyStatus
		assets   []AssetStudioProvider
		assetErr error
	)
	wg.Add(2)
	go func() { defer wg.Done(); comfy = s.ComfyStatus(ctx) }()
	go func() { defer wg.Done(); assets, assetErr = s.AssetStudioProviders(ctx) }()
	wg.Wait()

	return []model.AIProvider{
		s.openAIProvider(cfg),
		s.geminiProvider(cfg),
		comfyProvider(cfg, comfy),
		assetStudioProvider(cfg, assets, assetErr),
		codexProvider(cfg),
	}
}

func (s *Service) openAIProvider(cfg Config) model.AIProvider {
	c := cfg.openAICreds()
	p := model.AIProvider{
		ID:           ProviderOpenAI,
		Name:         "OpenAI GPT Image",
		Vendor:       "OpenAI",
		Kind:         model.KindImage,
		Description:  "GPT Image 2.5 Flare / Sunburst thumbnails (1536x864, cropped to 1280x720). Reference images use the edits endpoint. Uses the OpenAI API key.",
		Enabled:      !cfg.disabled(ProviderOpenAI),
		HasKey:       c.key != "",
		KeyHint:      keyHint(c.key),
		NeedsKey:     true,
		BaseURL:      c.base,
		DefaultModel: c.model,
		Models:       append([]string(nil), OpenAIImageModels...),
		Capabilities: []string{"image"},
		Installed:    true,
		DocsURL:      "https://developers.openai.com/api/docs/guides/image-generation",
		KeyURL:       "https://platform.openai.com/api-keys",
	}
	setKeyStatus(&p, "~$0.04 per high-quality thumbnail (gpt-image-2.5)")
	return p
}

func (s *Service) geminiProvider(cfg Config) model.AIProvider {
	c := cfg.geminiCreds()
	p := model.AIProvider{
		ID:           ProviderGemini,
		Name:         "Google Nano Banana",
		Vendor:       "Google",
		Kind:         model.KindImage,
		Description:  "Gemini image models (Nano Banana 2.1, Nano Banana Pro, 2 Lite) at 16:9 with optional reference image. Uses the Gemini API key.",
		Enabled:      !cfg.disabled(ProviderGemini),
		HasKey:       c.key != "",
		KeyHint:      keyHint(c.key),
		NeedsKey:     true,
		BaseURL:      c.base,
		DefaultModel: c.model,
		Models:       append([]string(nil), GeminiImageModels...),
		Capabilities: []string{"image"},
		Installed:    true,
		DocsURL:      "https://ai.google.dev/gemini-api/docs/image-generation",
		KeyURL:       "https://aistudio.google.com/apikey",
	}
	setKeyStatus(&p, "~$0.034 per 1K image (Nano Banana 2.1), $0.134 (Pro)")
	return p
}

func setKeyStatus(p *model.AIProvider, ready string) {
	switch {
	case !p.Enabled:
		p.Status, p.StatusText = "disabled", "Disabled in settings"
	case !p.HasKey:
		p.Status, p.StatusText = "missing_key", "Add an API key"
	default:
		p.Status, p.StatusText = "ready", ready
	}
}

func comfyProvider(cfg Config, st ComfyStatus) model.AIProvider {
	p := model.AIProvider{
		ID:           ProviderComfy,
		Name:         "ComfyUI",
		Vendor:       "ComfyUI (local)",
		Kind:         model.KindLocal,
		Description:  "Local ComfyUI workflows with {{placeholders}}: txt2img, img2img and image-to-video (SVD, MiniMax, Wan ...).",
		Enabled:      !cfg.disabled(ProviderComfy),
		BaseURL:      cfg.ComfyURL,
		Models:       st.Checkpoints,
		Capabilities: []string{"image", "video"},
		Installed:    st.Online,
		Version:      st.Version,
		DocsURL:      "https://docs.comfy.org",
		KeyURL:       "https://github.com/comfyanonymous/ComfyUI",
	}
	if p.Models == nil {
		p.Models = []string{}
	}
	if len(st.Checkpoints) > 0 {
		p.DefaultModel = st.Checkpoints[0]
	}
	switch {
	case !p.Enabled:
		p.Status, p.StatusText = "disabled", "Disabled in settings"
	case !st.Online:
		p.Status, p.StatusText = "offline", "Start ComfyUI at "+cfg.ComfyURL
	default:
		p.Status = "ready"
		var parts []string
		if st.Device != "" {
			parts = append(parts, st.Device)
		}
		if st.VRAMTotalMB > 0 {
			parts = append(parts, fmt.Sprintf("%d/%d MB VRAM free", st.VRAMFreeMB, st.VRAMTotalMB))
		}
		parts = append(parts, fmt.Sprintf("%d checkpoint(s)", len(st.Checkpoints)))
		if st.QueueRunning+st.QueuePending > 0 {
			parts = append(parts, fmt.Sprintf("queue %d running / %d pending", st.QueueRunning, st.QueuePending))
		}
		p.StatusText = strings.Join(parts, " - ")
	}
	return p
}

func assetStudioProvider(cfg Config, list []AssetStudioProvider, err error) model.AIProvider {
	p := model.AIProvider{
		ID:           ProviderAssetStudio,
		Name:         "Asset Studio",
		Vendor:       "Asset Studio (local)",
		Kind:         model.KindLocal,
		Description:  "The local Asset Studio image pipeline; its image providers (diffusers, ComfyUI, GPT Image, Nano Banana ...) are offered as models.",
		Enabled:      !cfg.disabled(ProviderAssetStudio),
		BaseURL:      cfg.AssetStudioURL,
		Models:       []string{},
		Capabilities: []string{"image"},
		Installed:    err == nil,
		DocsURL:      cfg.AssetStudioURL + "/docs",
	}
	var ready []string
	for _, a := range list {
		p.Models = append(p.Models, a.ID)
		if a.Available {
			ready = append(ready, a.ID)
		}
	}
	p.DefaultModel = defaultAssetProvider(list)
	switch {
	case !p.Enabled:
		p.Status, p.StatusText = "disabled", "Disabled in settings"
	case errors.Is(err, ErrOffline):
		p.Status, p.StatusText = "offline", "Asset Studio is not reachable at "+cfg.AssetStudioURL
	case err != nil:
		p.Installed = true // reachable but slow or failing
		p.Status, p.StatusText = "error", "Asset Studio did not answer: "+truncate(err.Error(), 200)
	case len(ready) == 0:
		p.Status, p.StatusText = "error", "No image provider is available in the Asset Studio"
	default:
		p.Status = "ready"
		p.StatusText = fmt.Sprintf("%d of %d image providers ready: %s", len(ready), len(list), strings.Join(ready, ", "))
	}
	return p
}
