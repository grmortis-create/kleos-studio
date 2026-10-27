package ai

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"kleos/internal/model"
)

// chatOK writes a minimal successful chat completion.
func chatOK(w http.ResponseWriter, model, content string, in, out int) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"model": model,
		"choices": []any{map[string]any{
			"index": 0, "finish_reason": "stop",
			"message": map[string]any{"role": "assistant", "content": content},
		}},
		"usage": map[string]any{"prompt_tokens": in, "completion_tokens": out},
	})
}

func readBody(t *testing.T, r *http.Request) map[string]any {
	t.Helper()
	b, err := io.ReadAll(r.Body)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("request body is not JSON: %v", err)
	}
	return m
}

func TestOAIClientRequestShape(t *testing.T) {
	var got map[string]any
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("path = %s", r.URL.Path)
		}
		auth = r.Header.Get("Authorization")
		got = readBody(t, r)
		chatOK(w, "gpt-6.1-sol", `{"ok":true}`, 120, 30)
	}))
	defer srv.Close()

	c := &oaiClient{provider: ProviderOpenAI, baseURL: srv.URL + "/v1", apiKey: "sk-test-1234", http: srv.Client(), maxRetries: 1}
	img := []byte("\x89PNG\r\n\x1a\n0000000000")
	res, err := c.chat(context.Background(), oaiChatParams{
		Model: "gpt-6.1-sol", System: "sys", Prompt: "hello", Images: [][]byte{img},
		JSON: true, MaxTokens: 500, MaxTokensField: "max_completion_tokens", ReasoningEffort: "medium",
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != `{"ok":true}` || res.InTokens != 120 || res.OutTokens != 30 || res.Model != "gpt-6.1-sol" {
		t.Fatalf("unexpected result %+v", res)
	}
	if auth != "Bearer sk-test-1234" {
		t.Fatalf("auth header = %q", auth)
	}
	if got["model"] != "gpt-6.1-sol" || got["max_completion_tokens"] != 500.0 || got["reasoning_effort"] != "medium" {
		t.Fatalf("body = %v", got)
	}
	if _, ok := got["max_tokens"]; ok {
		t.Fatal("max_tokens must not be sent when max_completion_tokens is used")
	}
	if rf, _ := got["response_format"].(map[string]any); rf["type"] != "json_object" {
		t.Fatalf("response_format = %v", got["response_format"])
	}
	msgs := got["messages"].([]any)
	if len(msgs) != 2 || msgs[0].(map[string]any)["role"] != "system" {
		t.Fatalf("messages = %v", msgs)
	}
	parts := msgs[1].(map[string]any)["content"].([]any)
	if len(parts) != 2 {
		t.Fatalf("want text + image parts, got %v", parts)
	}
	url := parts[1].(map[string]any)["image_url"].(map[string]any)["url"].(string)
	if !strings.HasPrefix(url, "data:image/png;base64,") {
		t.Fatalf("image url = %.40s", url)
	}
}

func TestOAIClientRetriesOn429And5xx(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&calls, 1)
		switch n {
		case 1:
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = io.WriteString(w, `{"error":{"message":"rate limited"}}`)
		case 2:
			w.WriteHeader(http.StatusBadGateway)
			_, _ = io.WriteString(w, `upstream down`)
		default:
			chatOK(w, "m", "fine", 1, 1)
		}
	}))
	defer srv.Close()
	c := &oaiClient{provider: "custom", baseURL: srv.URL, http: srv.Client(), maxRetries: 3, baseBackoff: time.Millisecond}
	res, err := c.chat(context.Background(), oaiChatParams{Model: "m", Prompt: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "fine" || atomic.LoadInt32(&calls) != 3 {
		t.Fatalf("text=%q calls=%d", res.Text, calls)
	}
}

func TestOAIClientNoRetryOn4xx(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"error":{"message":"Incorrect API key provided"}}`)
	}))
	defer srv.Close()
	c := &oaiClient{provider: ProviderOpenAI, baseURL: srv.URL, http: srv.Client(), maxRetries: 3, baseBackoff: time.Millisecond}
	_, err := c.chat(context.Background(), oaiChatParams{Model: "m", Prompt: "x"})
	var ae *APIError
	if !errors.As(err, &ae) || ae.StatusCode != 401 || !strings.Contains(ae.Message, "Incorrect API key") {
		t.Fatalf("err = %v", err)
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
}

func TestOAIClientGivesUpAfterRetries(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	c := &oaiClient{provider: "custom", baseURL: srv.URL, http: srv.Client(), maxRetries: 2, baseBackoff: time.Millisecond}
	_, err := c.chat(context.Background(), oaiChatParams{Model: "m", Prompt: "x"})
	var ae *APIError
	if !errors.As(err, &ae) || ae.StatusCode != 503 {
		t.Fatalf("err = %v", err)
	}
	if calls != 3 {
		t.Fatalf("calls = %d, want 3", calls)
	}
}

func TestOAIClientFallsBackWithoutJSONMode(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		body := readBody(t, r)
		if _, ok := body["response_format"]; ok {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":{"message":"response_format json_object is not supported by this model"}}`)
			return
		}
		chatOK(w, "local", `{"a":1}`, 5, 5)
	}))
	defer srv.Close()
	c := &oaiClient{provider: ProviderCustom, baseURL: srv.URL, http: srv.Client(), maxRetries: 1}
	res, err := c.chat(context.Background(), oaiChatParams{Model: "local", Prompt: "x", JSON: true})
	if err != nil || res.Text != `{"a":1}` || calls != 2 {
		t.Fatalf("res=%v err=%v calls=%d", res, err, calls)
	}
}

func TestOAIClientPerAttemptTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}))
	defer srv.Close()
	c := &oaiClient{provider: "custom", baseURL: srv.URL, http: srv.Client(), maxRetries: 1, baseBackoff: time.Millisecond, timeout: 50 * time.Millisecond}
	start := time.Now()
	_, err := c.chat(context.Background(), oaiChatParams{Model: "m", Prompt: "x"})
	var ae *APIError
	if !errors.As(err, &ae) || ae.StatusCode != http.StatusRequestTimeout {
		t.Fatalf("err = %v", err)
	}
	if time.Since(start) > 1500*time.Millisecond {
		t.Fatalf("timeout not enforced: %s", time.Since(start))
	}
}

func TestOAIClientEdgeResponses(t *testing.T) {
	tests := []struct {
		name    string
		handler func(w http.ResponseWriter)
		check   func(t *testing.T, res *oaiResult, err error)
	}{
		{
			name: "content as parts",
			handler: func(w http.ResponseWriter) {
				_, _ = io.WriteString(w, `{"choices":[{"message":{"content":[{"type":"text","text":"Hel"},{"type":"text","text":"lo"}]}}]}`)
			},
			check: func(t *testing.T, res *oaiResult, err error) {
				if err != nil || res.Text != "Hello" {
					t.Fatalf("res=%v err=%v", res, err)
				}
			},
		},
		{
			name: "refusal",
			handler: func(w http.ResponseWriter) {
				_, _ = io.WriteString(w, `{"choices":[{"message":{"content":null,"refusal":"I can't help with that."}}]}`)
			},
			check: func(t *testing.T, res *oaiResult, err error) {
				if !errors.Is(err, ErrRefused) {
					t.Fatalf("err = %v", err)
				}
			},
		},
		{
			name: "empty after reasoning",
			handler: func(w http.ResponseWriter) {
				_, _ = io.WriteString(w, `{"choices":[{"finish_reason":"length","message":{"content":""}}],"usage":{"prompt_tokens":10,"completion_tokens":500}}`)
			},
			check: func(t *testing.T, res *oaiResult, err error) {
				if err == nil || !strings.Contains(err.Error(), "output limit") || res == nil || res.OutTokens != 500 {
					t.Fatalf("res=%v err=%v", res, err)
				}
			},
		},
		{
			name: "openrouter cost",
			handler: func(w http.ResponseWriter) {
				_, _ = io.WriteString(w, `{"model":"anthropic/claude-opus-5.5","choices":[{"message":{"content":"ok"}}],"usage":{"prompt_tokens":10,"completion_tokens":2,"cost":0.0123}}`)
			},
			check: func(t *testing.T, res *oaiResult, err error) {
				if err != nil || res.Cost != 0.0123 {
					t.Fatalf("res=%v err=%v", res, err)
				}
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { tc.handler(w) }))
			defer srv.Close()
			c := &oaiClient{provider: "custom", baseURL: srv.URL, http: srv.Client()}
			res, err := c.chat(context.Background(), oaiChatParams{Model: "m", Prompt: "x"})
			tc.check(t, res, err)
		})
	}
}

func TestOAIClientGeminiArrayError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `[{"error":{"code":400,"message":"API key not valid. Please pass a valid API key.","status":"INVALID_ARGUMENT"}}]`)
	}))
	defer srv.Close()
	c := &oaiClient{provider: ProviderGemini, baseURL: srv.URL, http: srv.Client()}
	_, err := c.chat(context.Background(), oaiChatParams{Model: "gemini-3.8-flash", Prompt: "x"})
	if err == nil || !strings.Contains(err.Error(), "API key not valid") {
		t.Fatalf("err = %v", err)
	}
}

func TestListModelsFiltersAndStripsPrefix(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/models" {
			t.Errorf("path %s", r.URL.Path)
		}
		_, _ = io.WriteString(w, `{"data":[{"id":"models/gemini-3.8-flash"},{"id":"models/gemini-embedding-001"},{"id":"models/gemini-3.8-flash-tts"},{"id":"models/gemini-4-argon"}]}`)
	}))
	defer srv.Close()
	store := newFakeStore(model.AIProviderConfig{ID: ProviderGemini, Enabled: true, APIKey: "k", BaseURL: srv.URL})
	m := newTestManager(t, store, nil)
	got, err := m.ListModels(context.Background(), ProviderGemini)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, ",") != "gemini-3.8-flash,gemini-4-argon" {
		t.Fatalf("models = %v", got)
	}
}

func TestCompleteRecordsUsageAndCost(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readBody(t, r)
		if body["model"] == "bad-model" {
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"error":{"message":"model not found"}}`)
			return
		}
		chatOK(w, "gpt-6.1-sol", "OK", 1_000_000, 100_000)
	}))
	defer srv.Close()
	store := newFakeStore(model.AIProviderConfig{ID: ProviderOpenAI, Enabled: true, APIKey: "sk-abc", BaseURL: srv.URL})
	m := newTestManager(t, store, nil)

	resp, err := m.Complete(context.Background(), Request{Provider: ProviderOpenAI, Model: "gpt-6.1-sol", Prompt: "Reply with OK", Task: "test", User: "maria"})
	if err != nil {
		t.Fatal(err)
	}
	// gpt-6.1-sol: $2 in + $10 out per 1M -> 2 + 1 = 3 USD
	if resp.CostUSD < 2.999 || resp.CostUSD > 3.001 || resp.Mode != "api" || resp.Provider != ProviderOpenAI {
		t.Fatalf("resp = %+v", resp)
	}
	if _, err := m.Complete(context.Background(), Request{Provider: ProviderOpenAI, Model: "bad-model", Prompt: "x", Task: "titles"}); err == nil {
		t.Fatal("want error")
	}
	ev := store.usage()
	if len(ev) != 2 {
		t.Fatalf("events = %d, want 2", len(ev))
	}
	if !ev[0].OK || ev[0].InTokens != 1_000_000 || ev[0].User != "maria" || ev[0].Task != "test" || ev[0].Model != "gpt-6.1-sol" {
		t.Fatalf("event 0 = %+v", ev[0])
	}
	if ev[1].OK || ev[1].Error == "" || ev[1].Task != "titles" {
		t.Fatalf("event 1 = %+v", ev[1])
	}

	// No key: no call, nothing recorded.
	m2 := newTestManager(t, newFakeStore(), nil)
	if _, err := m2.Complete(context.Background(), Request{Provider: ProviderOpenAI, Prompt: "x"}); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("err = %v", err)
	}
}

func TestCompleteDropsImagesWithoutVision(t *testing.T) {
	var parts int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readBody(t, r)
		msgs := body["messages"].([]any)
		if arr, ok := msgs[len(msgs)-1].(map[string]any)["content"].([]any); ok {
			parts = len(arr)
		}
		chatOK(w, "deepseek-v4-pro", "{}", 1, 1)
	}))
	defer srv.Close()
	store := newFakeStore(model.AIProviderConfig{ID: ProviderDeepSeek, Enabled: true, APIKey: "k", BaseURL: srv.URL})
	m := newTestManager(t, store, nil)
	_, err := m.Complete(context.Background(), Request{Provider: ProviderDeepSeek, Prompt: "x", Images: [][]byte{[]byte("\xff\xd8\xffjpeg")}})
	if err != nil {
		t.Fatal(err)
	}
	if parts != 0 {
		t.Fatalf("deepseek-v4-pro has no vision; got %d content parts", parts)
	}
}
