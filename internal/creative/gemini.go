package creative

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"kleos/internal/model"
)

// Gemini image ("Nano Banana") models, October 2026:
//   - gemini-nano-banana-2.1      Nano Banana 2.1 - recommended workhorse
//   - gemini-3-pro-image          Nano Banana Pro - premium, best text/brand control
//   - gemini-3.1-flash-image      Nano Banana 2 - previous workhorse
//   - gemini-3.1-flash-lite-image Nano Banana 2 Lite - cheapest, 1K only
//
// gemini-2.5-flash-image (the original Nano Banana) was shut down 2026-10-02.
const (
	DefaultGeminiImageModel = "gemini-nano-banana-2.1"
	defaultGeminiBase       = "https://generativelanguage.googleapis.com"
	geminiTimeout           = 3 * time.Minute
	geminiParallel          = 4
)

// GeminiImageModels are the suggested Gemini image models.
var GeminiImageModels = []string{
	"gemini-nano-banana-2.1",
	"gemini-3-pro-image",
	"gemini-3.1-flash-image",
	"gemini-3.1-flash-lite-image",
}

// GeminiImageCost estimates the USD cost of one generated image (Standard
// tier output price) plus prompt tokens.
func GeminiImageCost(mdl, imageSize string, promptTokens int) float64 {
	size := strings.ToUpper(strings.TrimSpace(imageSize))
	if size == "" {
		size = "1K"
	}
	var perImage map[string]float64
	inRate := 1.5 // USD per 1M input tokens
	switch {
	case strings.HasPrefix(mdl, "gemini-nano-banana"):
		perImage = map[string]float64{"1K": 0.0336, "2K": 0.0504, "4K": 0.113}
	case strings.HasPrefix(mdl, "gemini-3.1-flash-lite-image"):
		perImage, inRate = map[string]float64{"1K": 0.0336}, 0.25
	case strings.HasPrefix(mdl, "gemini-3.1-flash-image"):
		perImage, inRate = map[string]float64{"512": 0.045, "1K": 0.067, "2K": 0.101, "4K": 0.151}, 0.5
	case strings.HasPrefix(mdl, "gemini-3-pro-image"):
		perImage, inRate = map[string]float64{"1K": 0.134, "2K": 0.134, "4K": 0.24}, 2
	case strings.HasPrefix(mdl, "gemini-2.5-flash-image"):
		perImage, inRate = map[string]float64{"1K": 0.039}, 0.3
	default:
		perImage = map[string]float64{"1K": 0.0336, "2K": 0.0504, "4K": 0.113}
	}
	price, ok := perImage[size]
	if !ok {
		price = perImage["1K"]
	}
	return price + float64(promptTokens)*inRate/1e6
}

type geminiCreds struct {
	key   string
	base  string
	model string
}

func (c Config) geminiCreds() geminiCreds {
	img := c.providerConfig(ProviderGemini)
	txt := c.providerConfig("gemini")
	return geminiCreds{
		key:   firstNonEmpty(img.APIKey, txt.APIKey),
		base:  normalizeGeminiBase(firstNonEmpty(img.BaseURL, txt.BaseURL, defaultGeminiBase)),
		model: firstNonEmpty(img.DefaultModel, DefaultGeminiImageModel),
	}
}

// normalizeGeminiBase returns the API root including the version segment.
func normalizeGeminiBase(base string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if u, err := url.Parse(base); err == nil && (u.Path == "" || u.Path == "/") {
		return base + "/v1beta"
	}
	return base
}

// geminiRequest is the generateContent payload.
type geminiRequest struct {
	Contents         []geminiContent `json:"contents"`
	GenerationConfig geminiGenConfig `json:"generationConfig"`
}

type geminiContent struct {
	Role  string       `json:"role,omitempty"`
	Parts []geminiPart `json:"parts"`
}

type geminiPart struct {
	Text       string        `json:"text,omitempty"`
	InlineData *geminiInline `json:"inline_data,omitempty"`
}

type geminiInline struct {
	MimeType string `json:"mime_type"`
	Data     string `json:"data"`
}

type geminiGenConfig struct {
	ResponseModalities []string          `json:"responseModalities"`
	ImageConfig        map[string]string `json:"imageConfig,omitempty"`
}

// buildGeminiRequest builds the generateContent body for one image.
func buildGeminiRequest(req ImageRequest) (geminiRequest, string) {
	parts := []geminiPart{{Text: promptWithNegative(req.Prompt, req.NegativePrompt)}}
	if len(req.Reference) > 0 {
		ct := http.DetectContentType(req.Reference)
		if i := strings.IndexByte(ct, ';'); i >= 0 {
			ct = ct[:i]
		}
		parts = append(parts, geminiPart{InlineData: &geminiInline{MimeType: ct, Data: base64.StdEncoding.EncodeToString(req.Reference)}})
	}
	imageSize := paramString(req.Params, "imageSize")
	if imageSize == "" {
		imageSize = "1K"
	}
	aspect := paramString(req.Params, "aspectRatio")
	if aspect == "" {
		aspect = "16:9"
	}
	return geminiRequest{
		Contents: []geminiContent{{Role: "user", Parts: parts}},
		GenerationConfig: geminiGenConfig{
			ResponseModalities: []string{"IMAGE"},
			ImageConfig:        map[string]string{"aspectRatio": aspect, "imageSize": imageSize},
		},
	}, imageSize
}

// geminiResponse is the generateContent response (camelCase; snake_case
// inline_data is accepted too).
type geminiResponse struct {
	Candidates []struct {
		Content struct {
			Parts []struct {
				Text        string             `json:"text"`
				Thought     bool               `json:"thought"`
				InlineData  *geminiInlineResp  `json:"inlineData"`
				InlineData2 *geminiInlineResp2 `json:"inline_data"`
			} `json:"parts"`
		} `json:"content"`
		FinishReason  string `json:"finishReason"`
		FinishMessage string `json:"finishMessage"`
	} `json:"candidates"`
	PromptFeedback *struct {
		BlockReason        string `json:"blockReason"`
		BlockReasonMessage string `json:"blockReasonMessage"`
	} `json:"promptFeedback"`
	UsageMetadata *struct {
		PromptTokenCount     int `json:"promptTokenCount"`
		CandidatesTokenCount int `json:"candidatesTokenCount"`
		TotalTokenCount      int `json:"totalTokenCount"`
	} `json:"usageMetadata"`
	Error *apiErrorBody `json:"error"`
}

type geminiInlineResp struct {
	MimeType string `json:"mimeType"`
	Data     string `json:"data"`
}

type geminiInlineResp2 struct {
	MimeType string `json:"mime_type"`
	Data     string `json:"data"`
}

// parseGeminiImage returns the final (non-thought) image of the response.
func parseGeminiImage(resp geminiResponse) ([]byte, error) {
	if resp.Error != nil {
		return nil, errors.New(resp.Error.String())
	}
	if resp.PromptFeedback != nil && resp.PromptFeedback.BlockReason != "" {
		return nil, fmt.Errorf("prompt blocked (%s) %s", resp.PromptFeedback.BlockReason, resp.PromptFeedback.BlockReasonMessage)
	}
	var (
		last   string
		texts  []string
		reason string
	)
	for _, c := range resp.Candidates {
		if c.FinishReason != "" && c.FinishReason != "STOP" {
			reason = strings.TrimSpace(c.FinishReason + " " + c.FinishMessage)
		}
		for _, p := range c.Content.Parts {
			if p.Thought {
				continue // interim "thought images" are not the result
			}
			switch {
			case p.InlineData != nil && strings.HasPrefix(p.InlineData.MimeType, "image/") && p.InlineData.Data != "":
				last = p.InlineData.Data
			case p.InlineData2 != nil && strings.HasPrefix(p.InlineData2.MimeType, "image/") && p.InlineData2.Data != "":
				last = p.InlineData2.Data
			case strings.TrimSpace(p.Text) != "":
				texts = append(texts, strings.TrimSpace(p.Text))
			}
		}
		if last != "" {
			break
		}
	}
	if last == "" {
		msg := "no image returned"
		if reason != "" {
			msg += " (finishReason " + reason + ")"
		}
		if len(texts) > 0 {
			msg += ": " + truncate(strings.Join(texts, " "), 300)
		}
		return nil, errors.New(msg)
	}
	b, err := base64.StdEncoding.DecodeString(last)
	if err != nil {
		return nil, fmt.Errorf("decode image: %w", err)
	}
	return b, nil
}

func (s *Service) generateGemini(ctx context.Context, cfg Config, req ImageRequest, progress Progress) ([]model.GeneratedImage, error) {
	creds := cfg.geminiCreds()
	if creds.key == "" {
		return nil, fmt.Errorf("%w: add a Google Gemini API key in Settings > AI providers", ErrNotConfigured)
	}
	mdl := firstNonEmpty(req.Model, creds.model)
	body, imageSize := buildGeminiRequest(req)
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("creative: gemini-image: build request: %w", err)
	}
	endpoint := creds.base + "/models/" + url.PathEscape(mdl) + ":generateContent"
	progress.report(0.1, fmt.Sprintf("Gemini %s: generating %d image(s)", mdl, req.Count))

	var (
		mu       sync.Mutex
		imgs     []model.GeneratedImage
		firstErr error
		done     int
		wg       sync.WaitGroup
		sem      = make(chan struct{}, geminiParallel)
	)
	for i := 0; i < req.Count; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				mu.Lock()
				if firstErr == nil {
					firstErr = ctx.Err()
				}
				mu.Unlock()
				return
			}
			g, err := s.geminiOne(ctx, cfg, endpoint, creds.key, payload, mdl, imageSize, req)
			mu.Lock()
			defer mu.Unlock()
			done++
			if err != nil {
				if firstErr == nil {
					firstErr = err
				}
			} else {
				imgs = append(imgs, g)
			}
			progress.report(0.1+0.85*float64(done)/float64(req.Count), fmt.Sprintf("%d/%d image(s) done", done, req.Count))
		}()
	}
	wg.Wait()
	if len(imgs) == 0 {
		return nil, firstErr
	}
	return imgs, nil
}

// geminiOne performs one generateContent call and saves its image.
func (s *Service) geminiOne(ctx context.Context, cfg Config, endpoint, key string, payload []byte, mdl, imageSize string, req ImageRequest) (model.GeneratedImage, error) {
	ctx, cancel := context.WithTimeout(ctx, geminiTimeout)
	defer cancel()
	start := time.Now()
	resp, err := callGemini(ctx, cfg.HTTP, endpoint, key, payload)
	ev := model.AIUsageEvent{Provider: ProviderGemini, Model: mdl, User: req.User, LatencyMs: int(time.Since(start).Milliseconds())}
	var raw []byte
	if err == nil {
		raw, err = parseGeminiImage(resp)
		if err != nil {
			err = fmt.Errorf("creative: gemini-image: %w", err)
		}
	}
	prompt := 0
	if resp.UsageMetadata != nil {
		prompt = resp.UsageMetadata.PromptTokenCount
		ev.InTokens, ev.OutTokens = resp.UsageMetadata.PromptTokenCount, resp.UsageMetadata.CandidatesTokenCount
	}
	if err != nil {
		ev.Error = err.Error()
		cfg.record(ev)
		return model.GeneratedImage{}, err
	}
	ev.OK = true
	ev.CostUSD = GeminiImageCost(mdl, imageSize, prompt)
	cfg.record(ev)
	return saveThumbnail(cfg.MediaDir, raw, ProviderGemini, mdl, req.Prompt)
}

// callGemini posts the request, retrying once on 429/5xx.
func callGemini(ctx context.Context, hc *http.Client, endpoint, key string, payload []byte) (geminiResponse, error) {
	var out geminiResponse
	for attempt := 0; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
		if err != nil {
			return out, err
		}
		req.Header.Set("x-goog-api-key", key)
		req.Header.Set("Content-Type", "application/json")
		resp, err := hc.Do(req)
		if err != nil {
			return out, fmt.Errorf("creative: gemini-image: %w", err)
		}
		raw, rerr := readLimited(resp.Body, maxJSONBytes)
		resp.Body.Close()
		if rerr != nil {
			return out, fmt.Errorf("creative: gemini-image: read response: %w", rerr)
		}
		if resp.StatusCode >= 200 && resp.StatusCode <= 299 {
			if err := json.Unmarshal(raw, &out); err != nil {
				return out, fmt.Errorf("creative: gemini-image: decode response: %w", err)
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
		return out, fmt.Errorf("creative: gemini-image: HTTP %d: %s", resp.StatusCode, msg)
	}
}
