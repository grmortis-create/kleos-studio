// Package creative generates thumbnail images and videos (OpenAI GPT Image,
// Google Gemini "Nano Banana", local ComfyUI workflows, the local Asset Studio)
// and connects to the external clip system (long video -> Shorts).
//
// Every generated thumbnail is normalised to a 1280x720 JPEG (via
// analysis.ToThumbnailJPEG) and stored under MediaDir/generated/<yyyymmdd>/,
// served by the API at /media/generated/...
package creative

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"kleos/internal/model"
)

// ErrOffline is returned when a local service is not reachable.
var ErrOffline = errors.New("creative: service offline")

// ErrNotConfigured is returned when a provider has no API key.
var ErrNotConfigured = errors.New("creative: provider not configured")

// ErrNotFound is returned for unknown workflows, clips or jobs.
var ErrNotFound = errors.New("creative: not found")

// ErrBuiltin is returned when trying to delete a builtin workflow.
var ErrBuiltin = errors.New("creative: builtin workflows cannot be deleted")

// Provider ids handled by this package.
const (
	ProviderOpenAI      = "openai-image"
	ProviderGemini      = "gemini-image"
	ProviderComfy       = "comfyui"
	ProviderAssetStudio = "asset-studio"
	ProviderCodex       = "codex-image"
)

// Default service URLs.
const (
	DefaultComfyURL       = "http://127.0.0.1:8188"
	DefaultClipsURL       = "http://127.0.0.1:8099"
	DefaultAssetStudioURL = "http://127.0.0.1:8777"
)

// Thumbnail output size.
const (
	ThumbWidth  = 1280
	ThumbHeight = 720
)

const (
	maxImagesPerRequest = 8
	statusTimeout       = 2500 * time.Millisecond
	maxImageBytes       = 64 << 20 // decoded image payload limit
	maxJSONBytes        = 128 << 20
)

// Config configures the service.
type Config struct {
	MediaDir       string // generated files go to MediaDir/generated, served at /media/generated/...
	WorkflowsDir   string // ComfyUI workflow templates (*.json)
	ComfyURL       string // default http://127.0.0.1:8188
	ClipsURL       string // external clip system, default http://127.0.0.1:8099
	ClipsMode      string // auto (default) | builtin | external
	Builtin        BuiltinEngine
	AssetStudioURL string // default http://127.0.0.1:8777
	HTTP           *http.Client
	// ProviderConfig returns the stored config (API key, model) of a provider id
	// such as "openai" or "gemini" (keys are shared with the text providers).
	ProviderConfig func(id string) model.AIProviderConfig
	RecordUsage    func(ev model.AIUsageEvent)
	// CodexState / CodexImages connect the Codex CLI (internal/ai).
	CodexState  func() CodexState
	CodexImages func(ctx context.Context, prompt string, reference []byte, count int, progress func(done, total int)) ([][]byte, error)
}

// Service is safe for concurrent use.
type Service struct {
	mu  sync.RWMutex
	cfg Config
}

// New creates the service.
func New(cfg Config) *Service { return &Service{cfg: withDefaults(cfg)} }

// SetConfig replaces the configuration (URLs changed in settings).
func (s *Service) SetConfig(cfg Config) {
	s.mu.Lock()
	s.cfg = withDefaults(cfg)
	s.mu.Unlock()
}

// conf returns a snapshot of the configuration.
func (s *Service) conf() Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg
}

func withDefaults(cfg Config) Config {
	cfg.ComfyURL = trimBase(cfg.ComfyURL, DefaultComfyURL)
	cfg.ClipsURL = trimBase(cfg.ClipsURL, DefaultClipsURL)
	cfg.AssetStudioURL = trimBase(cfg.AssetStudioURL, DefaultAssetStudioURL)
	if cfg.HTTP == nil {
		// No global timeout: every call uses a context deadline sized to the
		// operation (status checks are short, generations and downloads long).
		cfg.HTTP = &http.Client{}
	}
	return cfg
}

func trimBase(u, def string) string {
	u = strings.TrimSpace(u)
	if u == "" {
		u = def
	}
	if !strings.Contains(u, "://") {
		u = "http://" + u
	}
	return strings.TrimRight(u, "/")
}

// providerConfig returns the stored config of id (zero value when unknown).
func (c Config) providerConfig(id string) model.AIProviderConfig {
	if c.ProviderConfig == nil {
		return model.AIProviderConfig{}
	}
	return c.ProviderConfig(id)
}

// disabled reports whether an image provider was explicitly disabled in settings.
func (c Config) disabled(id string) bool {
	pc := c.providerConfig(id)
	return pc.ID != "" && !pc.Enabled
}

func (c Config) record(ev model.AIUsageEvent) {
	if c.RecordUsage == nil {
		return
	}
	if ev.At.IsZero() {
		ev.At = time.Now().UTC()
	}
	if ev.Task == "" {
		ev.Task = model.TaskThumbnailImage
	}
	if ev.Mode == "" {
		ev.Mode = "image"
	}
	c.RecordUsage(ev)
}

// ImageRequest asks for thumbnail images.
type ImageRequest struct {
	Provider       string         `json:"provider"` // openai-image | gemini-image | comfyui | asset-studio | codex-image
	Model          string         `json:"model"`
	Prompt         string         `json:"prompt"`
	NegativePrompt string         `json:"negativePrompt"`
	Text           string         `json:"text"`      // exact text the image must show (optional)
	Mode           string         `json:"mode"`      // with a Reference: keep (default in the UI) | redesign
	TextStyle      string         `json:"textStyle"` // how the text looks (optional)
	Count          int            `json:"count"`
	Width          int            `json:"width"`      // default 1280
	Height         int            `json:"height"`     // default 720
	Reference      []byte         `json:"-"`          // optional reference image (edit / image-to-image)
	WorkflowID     string         `json:"workflowId"` // comfyui
	Seed           int64          `json:"seed"`
	Params         map[string]any `json:"params"`
	User           string         `json:"-"`
}

// Progress reports progress 0-1 with a message.
type Progress func(p float64, msg string)

func (p Progress) report(v float64, msg string) {
	if p == nil {
		return
	}
	if v < 0 {
		v = 0
	} else if v > 1 {
		v = 1
	}
	p(v, msg)
}

// GenerateImages creates images, converts them to 1280x720 JPEG and stores
// them under MediaDir/generated. Metrics/Score are filled by the caller.
//
// With Count > 1 some images may fail while others succeed; the successful
// ones are returned with a nil error. An error is returned only when no image
// could be produced.
func (s *Service) GenerateImages(ctx context.Context, req ImageRequest, progress Progress) ([]model.GeneratedImage, error) {
	cfg := s.conf()
	req.Prompt = strings.TrimSpace(req.Prompt)
	if req.Prompt == "" {
		return nil, errors.New("creative: prompt is required")
	}
	written := req.Prompt
	req.Text = cleanImageText(req.Text)
	keep := req.Mode == ModeKeep && len(req.Reference) > 0
	if keep {
		req.Prompt = withKeepText(keepBrief+req.Prompt, req.Text, req.TextStyle)
	} else {
		req.Prompt = withImageText(req.Prompt, req.Text, req.TextStyle)
	}
	if cfg.MediaDir == "" {
		return nil, errors.New("creative: media dir not configured")
	}
	if req.Count <= 0 {
		req.Count = 1
	}
	if req.Count > maxImagesPerRequest {
		req.Count = maxImagesPerRequest
	}
	if req.Width <= 0 || req.Height <= 0 {
		req.Width, req.Height = ThumbWidth, ThumbHeight
	}
	if req.Provider == "" {
		req.Provider = ProviderOpenAI
	}
	if !keep {
		req.Prompt = withClickBrief(req.Provider, req.Prompt)
	}
	if cfg.disabled(req.Provider) {
		return nil, fmt.Errorf("creative: provider %s is disabled", req.Provider)
	}
	progress.report(0.02, "Starting "+req.Provider)
	var (
		imgs []model.GeneratedImage
		err  error
	)
	switch req.Provider {
	case ProviderOpenAI:
		imgs, err = s.generateOpenAI(ctx, cfg, req, progress)
	case ProviderGemini:
		imgs, err = s.generateGemini(ctx, cfg, req, progress)
	case ProviderComfy:
		imgs, err = s.generateComfy(ctx, cfg, req, progress)
	case ProviderAssetStudio:
		imgs, err = s.generateAssetStudio(ctx, cfg, req, progress)
	case ProviderCodex:
		imgs, err = s.generateCodex(ctx, cfg, req, progress)
	default:
		return nil, fmt.Errorf("creative: unknown image provider %q", req.Provider)
	}
	if len(imgs) > 0 {
		for i := range imgs {
			imgs[i].Prompt, imgs[i].Text = written, req.Text
			if req.Text != "" {
				imgs[i].Style = strings.TrimSpace(req.TextStyle)
			}
		}
		progress.report(1, fmt.Sprintf("%d image(s) ready", len(imgs)))
		return imgs, nil
	}
	if err == nil {
		err = errors.New("creative: provider returned no image")
	}
	return nil, err
}

// DefaultTextStyle is used when the text has no style of its own.
const DefaultTextStyle = "heavy bold sans-serif capitals, white fill with a thick black outline and a soft shadow, about 20% of the image height, in the top-left or left third"

const maxImageText = 60

// withImageText adds the exact text that the image must show, and its style,
// to the prompt. Image models write short text well when it is quoted and
// spelled out; Greek text gets an extra line about the alphabet.
func withImageText(prompt, text, style string) string {
	text = cleanImageText(text)
	if text == "" {
		return prompt
	}
	style = strings.Join(strings.Fields(style), " ")
	if style == "" {
		style = DefaultTextStyle
	}
	var b strings.Builder
	b.WriteString(strings.TrimRight(prompt, " \n"))
	b.WriteString("\n\nTEXT IN THE IMAGE: write exactly this text, letter for letter, one time: \"" + text + "\"\n")
	if hasGreek(text) {
		b.WriteString("- The text is Greek: use exactly these Greek letters (no Latin look-alike letters, no added accents).\n")
	}
	b.WriteString("- Style: " + style + "\n")
	b.WriteString("- Make the text a main part of the design, bold and nice-looking like the thumbnails of top YouTube creators: huge, at most 2 lines, thick letters, strong contrast with a thick outline, a glow or a colored box.\n")
	b.WriteString("- Keep the bottom-right corner free (the video length badge covers it).\n")
	b.WriteString("- No other words, letters, numbers, logos or watermarks.")
	return b.String()
}

// clickBrief opens the prompt of the image models that follow long
// instructions (not ComfyUI or the Asset Studio: their diffusion models read
// only the first 77 CLIP tokens).
const clickBrief = "Design a YouTube thumbnail that viewers want to click (16:9, readable at phone size): one clear focal subject, a strong emotion or a clear result, bold contrast and rich colors, a clean background, a professional look like the thumbnails of top YouTube creators. It must show what the video really contains.\n\n"

func withClickBrief(provider, prompt string) string {
	if provider == ProviderComfy || provider == ProviderAssetStudio || strings.HasPrefix(prompt, clickBrief) {
		return prompt
	}
	return clickBrief + prompt
}

// Image modes with a reference image.
const (
	ModeKeep     = "keep"     // keep the picture, correct colors / contrast, add text
	ModeRedesign = "redesign" // a new design based on the picture
)

// keepBrief opens the prompt in keep mode: an edit, not a new design.
const keepBrief = "Edit the attached image. It must stay the same picture: keep every person, face, expression, object, logo, the composition, the framing and the background exactly as they are. " +
	"Do not crop, zoom, redraw, move, add or remove anything, and do not change the style. " +
	"Only correct the colors, contrast, brightness and sharpness where it helps, so the picture stands out at phone size: subtle and natural, no oversaturation. Keep the full 16:9 frame.\n\n"

// withKeepText adds the text instruction of keep mode: the text goes over
// the picture, everything else stays.
func withKeepText(prompt, text, style string) string {
	text = cleanImageText(text)
	if text == "" {
		return prompt
	}
	style = strings.Join(strings.Fields(style), " ")
	if style == "" {
		style = DefaultTextStyle
	}
	var b strings.Builder
	b.WriteString(strings.TrimRight(prompt, " \n"))
	b.WriteString("\n\nTEXT TO ADD: put exactly this text on the picture, letter for letter, one time: \"" + text + "\"\n")
	if hasGreek(text) {
		b.WriteString("- The text is Greek: use exactly these Greek letters (no Latin look-alike letters, no added accents).\n")
	}
	b.WriteString("- Style: " + style + "\n")
	b.WriteString("- Bold and nice-looking like the thumbnails of top YouTube creators: large, at most 2 lines, thick letters, strong contrast with a thick outline, a glow or a colored box.\n")
	b.WriteString("- Place it over a calm area of the picture, never over a face, and keep the bottom-right corner free (the video length badge covers it).\n")
	b.WriteString("- Add no other words. Everything else in the picture stays unchanged.")
	return b.String()
}

// cleanImageText trims quotes and spaces and cuts the text to maxImageText.
func cleanImageText(text string) string {
	text = strings.Join(strings.Fields(strings.Trim(strings.TrimSpace(text), `"“”«»`)), " ")
	if r := []rune(text); len(r) > maxImageText {
		text = string(r[:maxImageText])
	}
	return text
}

func hasGreek(s string) bool {
	for _, r := range s {
		if (r >= 0x0370 && r <= 0x03FF) || (r >= 0x1F00 && r <= 0x1FFF) {
			return true
		}
	}
	return false
}

// promptWithNegative turns a negative prompt into an instruction for models that
// have no negative-prompt parameter.
func promptWithNegative(prompt, negative string) string {
	negative = strings.TrimSpace(negative)
	if negative == "" {
		return prompt
	}
	return prompt + "\n\nAvoid: " + negative
}

// readLimited reads at most limit bytes of r and fails if the body is larger.
func readLimited(r io.Reader, limit int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("response larger than %d bytes", limit)
	}
	return b, nil
}

// paramString returns a string parameter from req.Params.
func paramString(params map[string]any, key string) string {
	if params == nil {
		return ""
	}
	switch v := params[key].(type) {
	case string:
		return strings.TrimSpace(v)
	case nil:
		return ""
	default:
		return strings.TrimSpace(fmt.Sprint(v))
	}
}

// truncate shortens s to n runes for error messages.
func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "..."
}
