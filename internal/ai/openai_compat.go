package ai

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

// APIError is an HTTP error returned by a provider API.
type APIError struct {
	Provider   string
	StatusCode int
	Message    string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("ai: %s: HTTP %d: %s", e.Provider, e.StatusCode, e.Message)
}

// Retryable reports whether the request may succeed when retried.
func (e *APIError) Retryable() bool {
	return e.StatusCode == http.StatusTooManyRequests || e.StatusCode == http.StatusRequestTimeout || e.StatusCode >= 500
}

// oaiClient is a minimal OpenAI-compatible Chat Completions client shared by
// openai, deepseek, gemini, openrouter, ollama and custom.
type oaiClient struct {
	provider string
	baseURL  string // without trailing slash, e.g. https://api.openai.com/v1
	apiKey   string
	http     *http.Client
	headers  map[string]string

	maxRetries  int
	baseBackoff time.Duration
	timeout     time.Duration // per attempt
}

// oaiMessage is one chat message; Content is a string or []oaiPart.
type oaiMessage struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

type oaiPart struct {
	Type     string       `json:"type"`
	Text     string       `json:"text,omitempty"`
	ImageURL *oaiImageURL `json:"image_url,omitempty"`
}

type oaiImageURL struct {
	URL string `json:"url"`
}

// oaiChatParams are the request knobs we use.
type oaiChatParams struct {
	Model           string
	System          string
	Prompt          string
	Images          [][]byte
	JSON            bool
	MaxTokens       int
	MaxTokensField  string // "max_tokens" (default) or "max_completion_tokens"
	ReasoningEffort string
	Extra           map[string]any // merged into the body (e.g. openrouter usage)
}

type oaiResult struct {
	Text         string
	Model        string
	InTokens     int
	OutTokens    int
	Cost         float64 // provider-reported cost (openrouter), 0 if absent
	FinishReason string
}

type oaiResponse struct {
	Model   string `json:"model"`
	Choices []struct {
		Message struct {
			Content   json.RawMessage `json:"content"`
			Refusal   string          `json:"refusal"`
			Reasoning string          `json:"reasoning_content"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage *struct {
		PromptTokens     int      `json:"prompt_tokens"`
		CompletionTokens int      `json:"completion_tokens"`
		Cost             *float64 `json:"cost"`
	} `json:"usage"`
	Error *oaiErrorBody `json:"error"`
}

type oaiErrorBody struct {
	Message string `json:"message"`
	Type    string `json:"type"`
	Code    any    `json:"code"`
}

// mimeOf returns the image MIME type of b (jpeg by default).
func mimeOf(b []byte) string {
	ct := http.DetectContentType(b)
	switch {
	case strings.HasPrefix(ct, "image/png"):
		return "image/png"
	case strings.HasPrefix(ct, "image/gif"):
		return "image/gif"
	case strings.HasPrefix(ct, "image/webp"):
		return "image/webp"
	}
	return "image/jpeg"
}

func (c *oaiClient) buildBody(p oaiChatParams, withJSON bool) map[string]any {
	msgs := make([]oaiMessage, 0, 2)
	if p.System != "" {
		msgs = append(msgs, oaiMessage{Role: "system", Content: p.System})
	}
	if len(p.Images) > 0 {
		parts := []oaiPart{{Type: "text", Text: p.Prompt}}
		for _, img := range p.Images {
			url := "data:" + mimeOf(img) + ";base64," + base64.StdEncoding.EncodeToString(img)
			parts = append(parts, oaiPart{Type: "image_url", ImageURL: &oaiImageURL{URL: url}})
		}
		msgs = append(msgs, oaiMessage{Role: "user", Content: parts})
	} else {
		msgs = append(msgs, oaiMessage{Role: "user", Content: p.Prompt})
	}
	body := map[string]any{
		"model":    p.Model,
		"messages": msgs,
		"stream":   false,
	}
	if p.MaxTokens > 0 {
		f := p.MaxTokensField
		if f == "" {
			f = "max_tokens"
		}
		body[f] = p.MaxTokens
	}
	if withJSON {
		body["response_format"] = map[string]string{"type": "json_object"}
	}
	if p.ReasoningEffort != "" {
		body["reasoning_effort"] = p.ReasoningEffort
	}
	for k, v := range p.Extra {
		body[k] = v
	}
	return body
}

// chat sends one chat completion with retries on 429 / 5xx / network errors.
// When JSON mode is rejected with a 400 it retries once without it.
func (c *oaiClient) chat(ctx context.Context, p oaiChatParams) (*oaiResult, error) {
	withJSON := p.JSON
	res, err := c.chatWithRetry(ctx, c.buildBody(p, withJSON))
	var ae *APIError
	if err != nil && withJSON && errors.As(err, &ae) && (ae.StatusCode == http.StatusBadRequest || ae.StatusCode == http.StatusUnprocessableEntity) &&
		mentionsJSONMode(ae.Message) {
		res, err = c.chatWithRetry(ctx, c.buildBody(p, false))
	}
	return res, err
}

func mentionsJSONMode(msg string) bool {
	m := strings.ToLower(msg)
	return strings.Contains(m, "response_format") || strings.Contains(m, "json_object") ||
		strings.Contains(m, "json mode") || strings.Contains(m, "response format")
}

func (c *oaiClient) chatWithRetry(ctx context.Context, body map[string]any) (*oaiResult, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("ai: %s: encode request: %w", c.provider, err)
	}
	retries := c.maxRetries
	backoff := c.baseBackoff
	if backoff <= 0 {
		backoff = time.Second
	}
	var lastErr error
	for attempt := 0; attempt <= retries; attempt++ {
		if attempt > 0 {
			wait := backoff << (attempt - 1)
			var ae *APIError
			if errors.As(lastErr, &ae) {
				if ra := retryAfter(ae); ra > 0 {
					wait = ra
				}
			}
			if wait > 30*time.Second {
				wait = 30 * time.Second
			}
			t := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				t.Stop()
				return nil, fmt.Errorf("ai: %s: %w (last error: %v)", c.provider, ctx.Err(), lastErr)
			case <-t.C:
			}
		}
		res, err := c.doChat(ctx, payload)
		if err == nil {
			return res, nil
		}
		lastErr = err
		if ctx.Err() != nil {
			return res, err
		}
		var ae *APIError
		if !errors.As(err, &ae) || !ae.Retryable() {
			// Not a transient HTTP failure (refusal, empty answer, 4xx ...):
			// return the partial result so its tokens are accounted.
			return res, err
		}
	}
	return nil, lastErr
}

// retryAfter parses a "retry after N" hint stored in the message by doChat.
func retryAfter(ae *APIError) time.Duration {
	const tag = "[retry-after="
	i := strings.Index(ae.Message, tag)
	if i < 0 {
		return 0
	}
	rest := ae.Message[i+len(tag):]
	j := strings.IndexByte(rest, ']')
	if j < 0 {
		return 0
	}
	sec, err := strconv.ParseFloat(rest[:j], 64)
	if err != nil || sec < 0 {
		return 0
	}
	return time.Duration(sec * float64(time.Second))
}

func (c *oaiClient) newRequest(ctx context.Context, method, path string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, body)
	if err != nil {
		return nil, fmt.Errorf("ai: %s: %w", c.provider, err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	if c.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}
	for k, v := range c.headers {
		req.Header.Set(k, v)
	}
	return req, nil
}

func (c *oaiClient) doChat(ctx context.Context, payload []byte) (*oaiResult, error) {
	timeout := c.timeout
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	actx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := c.newRequest(actx, http.MethodPost, "/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() == nil && actx.Err() != nil {
			// Per-attempt timeout: retryable like a 408.
			return nil, &APIError{Provider: c.provider, StatusCode: http.StatusRequestTimeout, Message: "request timed out after " + timeout.String()}
		}
		if ctx.Err() != nil {
			return nil, fmt.Errorf("ai: %s: %w", c.provider, ctx.Err())
		}
		// Network error: retry like a 503.
		return nil, &APIError{Provider: c.provider, StatusCode: http.StatusServiceUnavailable, Message: "network: " + err.Error()}
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, &APIError{Provider: c.provider, StatusCode: http.StatusServiceUnavailable, Message: "read body: " + err.Error()}
	}
	var out oaiResponse
	decErr := json.Unmarshal(raw, &out)
	if resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(raw))
		if decErr == nil && out.Error != nil && out.Error.Message != "" {
			msg = out.Error.Message
		} else {
			var arr []struct {
				Error *oaiErrorBody `json:"error"`
			}
			if json.Unmarshal(raw, &arr) == nil && len(arr) > 0 && arr[0].Error != nil { // Gemini wraps errors in an array
				msg = arr[0].Error.Message
			}
		}
		if len(msg) > 600 {
			msg = msg[:600] + "..."
		}
		if ra := resp.Header.Get("Retry-After"); ra != "" {
			if _, err := strconv.ParseFloat(ra, 64); err == nil {
				msg += " [retry-after=" + ra + "]"
			}
		}
		return nil, &APIError{Provider: c.provider, StatusCode: resp.StatusCode, Message: msg}
	}
	if decErr != nil {
		return nil, fmt.Errorf("ai: %s: decode response: %w", c.provider, decErr)
	}
	if out.Error != nil && out.Error.Message != "" { // some servers return 200 + error
		return nil, &APIError{Provider: c.provider, StatusCode: http.StatusBadGateway, Message: out.Error.Message}
	}
	if len(out.Choices) == 0 {
		return nil, fmt.Errorf("ai: %s: response has no choices", c.provider)
	}
	ch := out.Choices[0]
	text := contentText(ch.Message.Content)
	if text == "" && ch.Message.Refusal != "" {
		return nil, fmt.Errorf("%w: %s", ErrRefused, ch.Message.Refusal)
	}
	res := &oaiResult{Text: text, Model: out.Model, FinishReason: ch.FinishReason}
	if out.Usage != nil {
		res.InTokens = out.Usage.PromptTokens
		res.OutTokens = out.Usage.CompletionTokens
		if out.Usage.Cost != nil {
			res.Cost = *out.Usage.Cost
		}
	}
	if strings.TrimSpace(text) == "" {
		if ch.FinishReason == "length" {
			return res, fmt.Errorf("ai: %s: empty answer (output limit reached while reasoning)", c.provider)
		}
		if ch.FinishReason == "content_filter" {
			return res, fmt.Errorf("%w: content filter", ErrRefused)
		}
		return res, fmt.Errorf("ai: %s: empty answer", c.provider)
	}
	return res, nil
}

// contentText reads message.content as a string or an array of text parts.
func contentText(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &parts) == nil {
		var b strings.Builder
		for _, p := range parts {
			if p.Text != "" && (p.Type == "" || p.Type == "text" || p.Type == "output_text") {
				b.WriteString(p.Text)
			}
		}
		return b.String()
	}
	return ""
}

// oaiModel is one entry of GET /models.
type oaiModel struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Architecture *struct {
		InputModalities  []string `json:"input_modalities"`
		OutputModalities []string `json:"output_modalities"`
	} `json:"architecture"`
}

// listModels calls GET {base}/models.
func (c *oaiClient) listModels(ctx context.Context) ([]oaiModel, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := c.newRequest(ctx, http.MethodGet, "/models", nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("ai: %s: list models: %w", c.provider, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, fmt.Errorf("ai: %s: list models: %w", c.provider, err)
	}
	if resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(raw))
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return nil, &APIError{Provider: c.provider, StatusCode: resp.StatusCode, Message: msg}
	}
	var out struct {
		Data   []oaiModel `json:"data"`
		Models []oaiModel `json:"models"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("ai: %s: decode models: %w", c.provider, err)
	}
	list := out.Data
	if len(list) == 0 {
		list = out.Models
	}
	for i := range list {
		if list[i].ID == "" {
			list[i].ID = list[i].Name
		}
		list[i].ID = strings.TrimPrefix(list[i].ID, "models/") // Gemini
	}
	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	return list, nil
}

// chatModelFilter keeps text-chat models for a provider's /models listing.
func chatModelFilter(provider, id string) bool {
	l := strings.ToLower(id)
	bad := []string{"embed", "tts", "whisper", "transcribe", "realtime", "audio", "image", "dall-e",
		"moderation", "search", "davinci", "babbage", "-live", "live-", "computer-use", "instruct",
		"imagen", "veo", "lyria", "aqa", "omni", "translate", "nano-banana", "sora", "speech"}
	for _, b := range bad {
		if strings.Contains(l, b) {
			return false
		}
	}
	switch provider {
	case ProviderOpenAI:
		return strings.HasPrefix(l, "gpt-") || strings.HasPrefix(l, "o1") || strings.HasPrefix(l, "o3") ||
			strings.HasPrefix(l, "o4") || strings.HasPrefix(l, "chatgpt-") || strings.HasPrefix(l, "codex-")
	case ProviderGemini:
		return strings.HasPrefix(l, "gemini-") || strings.HasPrefix(l, "gemma-")
	}
	return true
}
