package creative

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strconv"
	"strings"
	"time"

	"kleos/internal/model"
)

// OpenAI image models (October 2026). gpt-image-2.5-flare is the fast
// everyday flagship, gpt-image-2.5-sunburst the precision/editing flagship.
// gpt-image-1 was retired on 2026-10-23; gpt-image-1.5 and gpt-image-1-mini
// retire on 2026-12-01.
const (
	DefaultOpenAIImageModel = "gpt-image-2.5-flare"
	defaultOpenAIBase       = "https://api.openai.com/v1"
	openAITimeout           = 4 * time.Minute // complex prompts can take ~2 min
)

// OpenAIImageModels are the suggested OpenAI image models.
var OpenAIImageModels = []string{
	"gpt-image-2.5-flare",
	"gpt-image-2.5-sunburst",
	"gpt-image-2",
	"gpt-image-1.5",
	"gpt-image-1-mini",
}

// openAITokenRates are USD per 1M tokens (Standard tier, Images API).
type tokenRates struct{ textIn, imageIn, imageOut float64 }

var openAITokenRates = []struct {
	prefix string
	rates  tokenRates
}{
	// Longest prefixes first.
	{"gpt-image-2.5", tokenRates{5, 8, 30}},
	{"gpt-image-2", tokenRates{5, 8, 30}},
	{"gpt-image-1.5", tokenRates{5, 8, 32}},
	{"gpt-image-1-mini", tokenRates{2, 2.5, 8}},
	{"gpt-image-1", tokenRates{5, 10, 40}},
	{"chatgpt-image-latest", tokenRates{5, 8, 32}},
}

// openAIPerImage is the per-image output estimate for a landscape image when
// the response carries no token usage.
func openAIPerImage(mdl, quality string) float64 {
	var table map[string]float64
	def := 0.05 // unknown model or "auto" quality
	switch {
	case strings.HasPrefix(mdl, "gpt-image-2.5"):
		table = map[string]float64{"low": 0.005, "medium": 0.011, "high": 0.041, "xhigh": 0.083, "max": 0.165}
		def = 0.041
	case strings.HasPrefix(mdl, "gpt-image-2"):
		table = map[string]float64{"low": 0.005, "medium": 0.041, "high": 0.165}
		def = 0.041
	case strings.HasPrefix(mdl, "gpt-image-1.5"), strings.HasPrefix(mdl, "chatgpt-image"):
		table = map[string]float64{"low": 0.013, "medium": 0.05, "high": 0.199}
	case strings.HasPrefix(mdl, "gpt-image-1-mini"):
		table = map[string]float64{"low": 0.0032, "medium": 0.0125, "high": 0.05}
		def = 0.0125
	}
	if v, ok := table[strings.ToLower(quality)]; ok {
		return v
	}
	return def
}

// OpenAIImageCost estimates the USD cost of one Images API call. With token
// usage it is exact (token rates); otherwise images * per-image estimate.
func OpenAIImageCost(mdl, quality string, images, textIn, imageIn, out int) float64 {
	if out > 0 {
		r := tokenRates{5, 8, 30}
		for _, e := range openAITokenRates {
			if strings.HasPrefix(mdl, e.prefix) {
				r = e.rates
				break
			}
		}
		return (float64(textIn)*r.textIn + float64(imageIn)*r.imageIn + float64(out)*r.imageOut) / 1e6
	}
	return float64(images) * openAIPerImage(mdl, quality)
}

// openAISize picks the request size closest to 16:9 that the model supports.
// GPT Image 2 and newer accept custom sizes (multiples of 16, >= 655,360 px);
// older models only offer 1536x1024 landscape (cropped to 16:9 afterwards).
func openAISize(mdl string) string {
	if strings.HasPrefix(mdl, "gpt-image-2") {
		return "1536x864"
	}
	return "1536x1024"
}

type openAICreds struct {
	key   string
	base  string
	model string
}

func (c Config) openAICreds() openAICreds {
	img := c.providerConfig(ProviderOpenAI)
	txt := c.providerConfig("openai")
	return openAICreds{
		key:   firstNonEmpty(img.APIKey, txt.APIKey),
		base:  normalizeOpenAIBase(firstNonEmpty(img.BaseURL, txt.BaseURL, defaultOpenAIBase)),
		model: currentOpenAIImageModel(img.DefaultModel),
	}
}

// retiredOpenAIImageModels no longer work; a saved default from an older
// version moves to the current default.
var retiredOpenAIImageModels = map[string]bool{"gpt-image-1": true, "dall-e-3": true, "dall-e-2": true}

func currentOpenAIImageModel(saved string) string {
	saved = strings.TrimSpace(saved)
	if saved == "" || retiredOpenAIImageModels[strings.ToLower(saved)] {
		return DefaultOpenAIImageModel
	}
	return saved
}

// normalizeOpenAIBase appends /v1 when the base URL has no path.
func normalizeOpenAIBase(base string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if u, err := url.Parse(base); err == nil && (u.Path == "" || u.Path == "/") {
		return base + "/v1"
	}
	return base
}

func firstNonEmpty(vs ...string) string {
	for _, v := range vs {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}
	return ""
}

// openAIParamKeys are request.Params forwarded to the Images API.
var openAIParamKeys = []string{"quality", "background", "moderation", "output_format", "output_compression", "input_fidelity", "size"}

// openAIImageRequest is the provider-neutral description of one call.
type openAIImageRequest struct {
	Model     string
	Prompt    string
	N         int
	Size      string
	Quality   string
	Extra     map[string]any // forwarded params
	Reference []byte
}

func newOpenAIImageRequest(creds openAICreds, req ImageRequest) openAIImageRequest {
	mdl := firstNonEmpty(req.Model, creds.model)
	r := openAIImageRequest{
		Model:     mdl,
		Prompt:    promptWithNegative(req.Prompt, req.NegativePrompt),
		N:         req.Count,
		Size:      openAISize(mdl),
		Quality:   "high",
		Extra:     map[string]any{},
		Reference: req.Reference,
	}
	// Keep mode: GPT Image 1 keeps faces and details much closer with high
	// input fidelity (other models do not know the parameter).
	if req.Mode == ModeKeep && len(req.Reference) > 0 && strings.HasPrefix(mdl, "gpt-image-1") {
		r.Extra["input_fidelity"] = "high"
	}
	for _, k := range openAIParamKeys {
		v, ok := req.Params[k]
		if !ok || v == nil || v == "" {
			continue
		}
		switch k {
		case "quality":
			r.Quality = fmt.Sprint(v)
		case "size":
			r.Size = fmt.Sprint(v)
		default:
			r.Extra[k] = v
		}
	}
	return r
}

// jsonBody is the /images/generations payload.
func (r openAIImageRequest) jsonBody() map[string]any {
	body := map[string]any{
		"model":   r.Model,
		"prompt":  r.Prompt,
		"n":       r.N,
		"size":    r.Size,
		"quality": r.Quality,
	}
	for k, v := range r.Extra {
		body[k] = v
	}
	return body
}

// multipartBody is the /images/edits payload (reference image as image[]).
func (r openAIImageRequest) multipartBody() ([]byte, string, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fields := [][2]string{
		{"model", r.Model},
		{"prompt", r.Prompt},
		{"n", strconv.Itoa(r.N)},
		{"size", r.Size},
		{"quality", r.Quality},
	}
	for k, v := range r.Extra {
		fields = append(fields, [2]string{k, fmt.Sprint(v)})
	}
	for _, f := range fields {
		if err := mw.WriteField(f[0], f[1]); err != nil {
			return nil, "", err
		}
	}
	ct := http.DetectContentType(r.Reference)
	if i := strings.IndexByte(ct, ';'); i >= 0 {
		ct = ct[:i]
	}
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", `form-data; name="image[]"; filename="reference`+mediaExt(r.Reference, ".png")+`"`)
	h.Set("Content-Type", ct)
	pw, err := mw.CreatePart(h)
	if err != nil {
		return nil, "", err
	}
	if _, err := pw.Write(r.Reference); err != nil {
		return nil, "", err
	}
	if err := mw.Close(); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), mw.FormDataContentType(), nil
}

// openAIImageResponse is the Images API response.
type openAIImageResponse struct {
	Data []struct {
		B64JSON       string `json:"b64_json"`
		URL           string `json:"url"`
		RevisedPrompt string `json:"revised_prompt"`
	} `json:"data"`
	Quality string `json:"quality"`
	Size    string `json:"size"`
	Usage   *struct {
		InputTokens        int `json:"input_tokens"`
		OutputTokens       int `json:"output_tokens"`
		InputTokensDetails struct {
			TextTokens  int `json:"text_tokens"`
			ImageTokens int `json:"image_tokens"`
		} `json:"input_tokens_details"`
	} `json:"usage"`
	Error *apiErrorBody `json:"error"`
}

type apiErrorBody struct {
	Message string `json:"message"`
	Type    string `json:"type"`
	Code    any    `json:"code"`
	Status  string `json:"status"` // Gemini
}

func (e *apiErrorBody) String() string {
	msg := strings.TrimSpace(e.Message)
	if msg == "" {
		msg = "request failed"
	}
	code := ""
	if e.Code != nil {
		code = fmt.Sprint(e.Code)
	}
	if code == "" || code == "<nil>" {
		code = firstNonEmpty(e.Type, e.Status)
	}
	if code != "" {
		return msg + " (" + code + ")"
	}
	return msg
}

// parseOpenAIImages extracts image bytes (b64_json or downloadable url).
func (s *Service) parseOpenAIImages(ctx context.Context, hc *http.Client, resp openAIImageResponse) ([][]byte, error) {
	var out [][]byte
	var firstErr error
	for _, d := range resp.Data {
		switch {
		case d.B64JSON != "":
			b, err := base64.StdEncoding.DecodeString(d.B64JSON)
			if err != nil {
				firstErr = fmt.Errorf("decode image: %w", err)
				continue
			}
			out = append(out, b)
		case d.URL != "":
			b, _, err := getBytes(ctx, hc, d.URL, maxImageBytes)
			if err != nil {
				firstErr = fmt.Errorf("download image: %w", err)
				continue
			}
			out = append(out, b)
		}
	}
	if len(out) == 0 && firstErr == nil {
		firstErr = errors.New("no image in response")
	}
	return out, firstErr
}

func (s *Service) generateOpenAI(ctx context.Context, cfg Config, req ImageRequest, progress Progress) ([]model.GeneratedImage, error) {
	creds := cfg.openAICreds()
	if creds.key == "" {
		return nil, fmt.Errorf("%w: add an OpenAI API key in Settings > AI providers", ErrNotConfigured)
	}
	r := newOpenAIImageRequest(creds, req)
	ctx, cancel := context.WithTimeout(ctx, openAITimeout)
	defer cancel()

	var (
		endpoint = creds.base + "/images/generations"
		body     []byte
		ctype    = "application/json"
		err      error
	)
	if len(req.Reference) > 0 {
		endpoint = creds.base + "/images/edits"
		body, ctype, err = r.multipartBody()
	} else {
		body, err = json.Marshal(r.jsonBody())
	}
	if err != nil {
		return nil, fmt.Errorf("creative: openai-image: build request: %w", err)
	}
	progress.report(0.1, fmt.Sprintf("OpenAI %s: generating %d image(s)", r.Model, r.N))
	start := time.Now()
	resp, err := s.callOpenAI(ctx, cfg.HTTP, endpoint, creds.key, body, ctype)
	ev := model.AIUsageEvent{Provider: ProviderOpenAI, Model: r.Model, User: req.User, LatencyMs: int(time.Since(start).Milliseconds())}
	if err != nil {
		ev.Error = err.Error()
		cfg.record(ev)
		return nil, err
	}
	raws, perr := s.parseOpenAIImages(ctx, cfg.HTTP, resp)
	quality := firstNonEmpty(resp.Quality, r.Quality)
	if resp.Usage != nil {
		ev.InTokens, ev.OutTokens = resp.Usage.InputTokens, resp.Usage.OutputTokens
		text, img := resp.Usage.InputTokensDetails.TextTokens, resp.Usage.InputTokensDetails.ImageTokens
		if text == 0 && img == 0 {
			text = resp.Usage.InputTokens
		}
		ev.CostUSD = OpenAIImageCost(r.Model, quality, len(raws), text, img, resp.Usage.OutputTokens)
	} else {
		ev.CostUSD = OpenAIImageCost(r.Model, quality, len(raws), 0, 0, 0)
	}
	ev.OK = len(raws) > 0
	if perr != nil && len(raws) == 0 {
		ev.Error = perr.Error()
	}
	cfg.record(ev)
	if len(raws) == 0 {
		return nil, fmt.Errorf("creative: openai-image: %w", perr)
	}
	progress.report(0.85, "Saving images")
	var imgs []model.GeneratedImage
	var saveErr error
	for _, raw := range raws {
		g, err := saveThumbnail(cfg.MediaDir, raw, ProviderOpenAI, r.Model, req.Prompt)
		if err != nil {
			saveErr = err
			continue
		}
		imgs = append(imgs, g)
	}
	if len(imgs) == 0 {
		return nil, saveErr
	}
	return imgs, nil
}

// callOpenAI posts the request, retrying once on 429/5xx.
func (s *Service) callOpenAI(ctx context.Context, hc *http.Client, endpoint, key string, body []byte, ctype string) (openAIImageResponse, error) {
	var out openAIImageResponse
	for attempt := 0; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
		if err != nil {
			return out, err
		}
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("Content-Type", ctype)
		req.Header.Set("Accept", "application/json")
		resp, err := hc.Do(req)
		if err != nil {
			return out, fmt.Errorf("creative: openai-image: %w", err)
		}
		raw, rerr := readLimited(resp.Body, maxJSONBytes)
		resp.Body.Close()
		if rerr != nil {
			return out, fmt.Errorf("creative: openai-image: read response: %w", rerr)
		}
		if resp.StatusCode >= 200 && resp.StatusCode <= 299 {
			if err := json.Unmarshal(raw, &out); err != nil {
				return out, fmt.Errorf("creative: openai-image: decode response: %w", err)
			}
			if out.Error != nil {
				return out, fmt.Errorf("creative: openai-image: %s", out.Error.String())
			}
			return out, nil
		}
		var eb struct {
			Error *apiErrorBody `json:"error"`
		}
		msg := truncate(string(raw), 300)
		if json.Unmarshal(raw, &eb) == nil && eb.Error != nil {
			msg = eb.Error.String()
		}
		if attempt == 0 && retryable(resp.StatusCode) {
			if err := sleepCtx(ctx, retryDelay(resp.Header.Get("Retry-After"))); err != nil {
				return out, err
			}
			continue
		}
		return out, fmt.Errorf("creative: openai-image: HTTP %d: %s", resp.StatusCode, msg)
	}
}

func retryable(status int) bool {
	return status == http.StatusTooManyRequests || status == http.StatusInternalServerError ||
		status == http.StatusBadGateway || status == http.StatusServiceUnavailable || status == http.StatusGatewayTimeout
}

// retryDelay honours a Retry-After header in seconds (2-10 s).
func retryDelay(h string) time.Duration {
	d := 2 * time.Second
	if n, err := strconv.Atoi(strings.TrimSpace(h)); err == nil && n > 0 {
		d = time.Duration(n) * time.Second
	}
	if d > 10*time.Second {
		d = 10 * time.Second
	}
	return d
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
