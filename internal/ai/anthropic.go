package ai

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"
	"github.com/anthropics/anthropic-sdk-go/packages/param"
	"github.com/anthropics/anthropic-sdk-go/shared/constant"
)

// ErrRefused is returned when the model (or its safety classifiers) declined
// the request.
var ErrRefused = errors.New("ai: the model declined the request")

const anthropicTimeout = 180 * time.Second

// anthropicClient builds an SDK client that ignores environment credentials
// (ANTHROPIC_API_KEY, profiles ...) so only the key stored in ViewForge is used.
func (m *Manager) anthropicClient(key, baseURL string) anthropic.Client {
	if baseURL == "" {
		baseURL = specs[ProviderAnthropic].BaseURL
	}
	return anthropic.NewClient(
		option.WithoutEnvironmentDefaults(),
		option.WithAPIKey(key),
		option.WithBaseURL(baseURL),
		option.WithHTTPClient(m.httpClient),
		option.WithMaxRetries(2), // 408 / 409 / 429 / 5xx with backoff
		option.WithRequestTimeout(anthropicTimeout),
	)
}

// claudeEffortRe matches the Claude models that accept output_config.effort:
// every 5.x model, Opus 4.5+ and Sonnet 4.6+ (not Haiku 4.5 / Sonnet 4.5).
var claudeEffortRe = regexp.MustCompile(`^claude-(?:(?:opus|sonnet|haiku|fable|mythos)-5|opus-4-[5-9]|sonnet-4-[6-9])`)

// claudeFallbackModels get the server-side refusal fallback by default.
var claudeFallbackModels = map[string]bool{
	"claude-opus-5-5": true, "claude-fable-5-1": true, "claude-sonnet-5-5": true, "claude-opus-5": true,
}

var validEfforts = map[string]bool{"low": true, "medium": true, "high": true, "xhigh": true, "max": true}

// completeAnthropic runs one Messages API call. Thinking is left to the
// model's adaptive default (never budget_tokens / temperature / prefill);
// depth is controlled with output_config.effort.
func (m *Manager) completeAnthropic(ctx context.Context, cfg providerConfig, req Request, modelID string) (*callResult, error) {
	client := m.anthropicClient(cfg.APIKey, cfg.BaseURL)

	blocks := make([]anthropic.BetaContentBlockParamUnion, 0, len(req.Images)+1)
	for _, img := range req.Images { // images before text, as recommended
		blocks = append(blocks, anthropic.NewBetaImageBlock(anthropic.BetaBase64ImageSourceParam{
			Data:      base64.StdEncoding.EncodeToString(img),
			MediaType: anthropic.BetaBase64ImageSourceMediaType(mimeOf(img)),
		}))
	}
	blocks = append(blocks, anthropic.NewBetaTextBlock(req.Prompt))

	maxTokens := req.MaxTokens
	if maxTokens <= 0 {
		maxTokens = 16000 // room for adaptive thinking + the answer (non-streaming safe)
	}
	params := anthropic.BetaMessageNewParams{
		Model:     anthropic.Model(modelID),
		MaxTokens: int64(maxTokens),
		Messages:  []anthropic.BetaMessageParam{anthropic.NewBetaUserMessage(blocks...)},
	}
	if req.System != "" {
		params.System = []anthropic.BetaTextBlockParam{{Text: req.System}}
	}
	if claudeEffortRe.MatchString(modelID) {
		effort := strings.ToLower(strings.TrimSpace(cfg.Extra["effort"]))
		if !validEfforts[effort] {
			effort = "medium"
		}
		params.OutputConfig = anthropic.BetaOutputConfigParam{Effort: anthropic.BetaOutputConfigEffort(effort)}
	}
	if req.User != "" {
		params.Metadata = anthropic.BetaMetadataParam{UserID: param.NewOpt(hashUser(req.User))}
	}

	useFallback := claudeFallbackModels[modelID] && !strings.EqualFold(cfg.Extra["fallback"], "off") && !m.fallbackRejected(modelID)
	if useFallback {
		fp := params
		fp.Betas = []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01}
		fp.Fallbacks = anthropic.BetaFallbacksParamUnion{OfDefault: constant.ValueOf[constant.Default]()}
		msg, err := client.Beta.Messages.New(ctx, fp)
		if err == nil {
			return anthropicResult(msg, modelID)
		}
		var apiErr *anthropic.Error
		if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusBadRequest {
			return nil, anthropicErr(err)
		}
		// The beta / fallbacks parameter was rejected (or the request is
		// invalid for another reason): retry once as a plain request.
		msg, err2 := client.Beta.Messages.New(ctx, params)
		if err2 != nil {
			return nil, anthropicErr(err2)
		}
		m.markFallbackRejected(modelID)
		return anthropicResult(msg, modelID)
	}
	msg, err := client.Beta.Messages.New(ctx, params)
	if err != nil {
		return nil, anthropicErr(err)
	}
	return anthropicResult(msg, modelID)
}

func anthropicErr(err error) error {
	var apiErr *anthropic.Error
	if errors.As(err, &apiErr) {
		msg := strings.TrimSpace(apiErr.RawJSON())
		var body struct {
			Error struct {
				Type    string `json:"type"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal([]byte(msg), &body) == nil && body.Error.Message != "" {
			msg = body.Error.Message
		}
		if msg == "" {
			msg = http.StatusText(apiErr.StatusCode)
		}
		if len(msg) > 600 {
			msg = msg[:600] + "..."
		}
		return &APIError{Provider: ProviderAnthropic, StatusCode: apiErr.StatusCode, Message: msg}
	}
	return fmt.Errorf("ai: anthropic: %w", err)
}

// anthropicResult checks stop_reason before reading content and computes
// token usage and cost (per attempt when a fallback model served the call).
func anthropicResult(msg *anthropic.BetaMessage, requested string) (*callResult, error) {
	served := string(msg.Model)
	if served == "" {
		served = requested
	}
	res := &callResult{Model: served}
	u := msg.Usage
	now := time.Now()
	if len(u.Iterations) > 0 {
		for _, it := range u.Iterations {
			mID := string(it.Model)
			if mID == "" {
				mID = requested
			}
			in := int(it.InputTokens + it.CacheCreationInputTokens + it.CacheReadInputTokens)
			res.InTokens += in
			res.OutTokens += int(it.OutputTokens)
			res.Cost += claudeCost(mID, it.InputTokens, it.CacheCreationInputTokens, it.CacheReadInputTokens, it.OutputTokens, now)
		}
	} else {
		res.InTokens = int(u.InputTokens + u.CacheCreationInputTokens + u.CacheReadInputTokens)
		res.OutTokens = int(u.OutputTokens)
		res.Cost = claudeCost(served, u.InputTokens, u.CacheCreationInputTokens, u.CacheReadInputTokens, u.OutputTokens, now)
	}
	if msg.StopReason == anthropic.BetaStopReasonRefusal {
		detail := strings.TrimSpace(string(msg.StopDetails.Category))
		if e := strings.TrimSpace(msg.StopDetails.Explanation); e != "" {
			detail = strings.TrimSpace(detail + " " + e)
		}
		if detail == "" {
			detail = "no details"
		}
		return res, fmt.Errorf("%w (%s)", ErrRefused, detail)
	}
	var b strings.Builder
	for _, block := range msg.Content {
		if t, ok := block.AsAny().(anthropic.BetaTextBlock); ok {
			b.WriteString(t.Text)
		}
	}
	res.Text = b.String()
	if strings.TrimSpace(res.Text) == "" {
		if msg.StopReason == anthropic.BetaStopReasonMaxTokens {
			return res, errors.New("ai: anthropic: output limit reached before the answer")
		}
		return res, errors.New("ai: anthropic: empty answer")
	}
	return res, nil
}

// claudeCost prices a Claude call: cache writes 1.25x, cache reads 0.1x input.
func claudeCost(modelID string, in, cacheWrite, cacheRead, out int64, t time.Time) float64 {
	p, ok := priceFor(modelID, t)
	if !ok {
		return 0
	}
	return (float64(in)*p.In + float64(cacheWrite)*p.In*1.25 + float64(cacheRead)*p.In*0.1 + float64(out)*p.Out) / 1e6
}

// listAnthropicModels lists models through the Models API.
func (m *Manager) listAnthropicModels(ctx context.Context, cfg providerConfig) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	client := m.anthropicClient(cfg.APIKey, cfg.BaseURL)
	pager := client.Models.ListAutoPaging(ctx, anthropic.ModelListParams{})
	var ids []string
	for pager.Next() {
		ids = append(ids, pager.Current().ID)
		if len(ids) > 500 {
			break
		}
	}
	if err := pager.Err(); err != nil {
		return nil, anthropicErr(err)
	}
	return ids, nil
}
