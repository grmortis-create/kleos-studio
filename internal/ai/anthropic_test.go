package ai

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"kleos/internal/model"
)

const claudeOKBody = `{"id":"msg_1","type":"message","role":"assistant","model":"claude-opus-5-5",
"content":[{"type":"text","text":"{\"titles\":[]}"}],"stop_reason":"end_turn","stop_sequence":null,
"usage":{"input_tokens":1000,"output_tokens":500,"cache_creation_input_tokens":0,"cache_read_input_tokens":0}}`

type capturedReq struct {
	path, beta, key string
	body            map[string]any
}

func claudeServer(t *testing.T, handle func(n int, r capturedReq, w http.ResponseWriter)) (*httptest.Server, *[]capturedReq) {
	t.Helper()
	var mu sync.Mutex
	var reqs []capturedReq
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cr := capturedReq{path: r.URL.Path, beta: r.Header.Get("anthropic-beta"), key: r.Header.Get("x-api-key")}
		if r.Method == http.MethodPost {
			cr.body = readBody(t, r)
		}
		mu.Lock()
		reqs = append(reqs, cr)
		n := len(reqs)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		handle(n, cr, w)
	}))
	t.Cleanup(srv.Close)
	return srv, &reqs
}

func TestAnthropicRequestShapeWithFallback(t *testing.T) {
	srv, reqs := claudeServer(t, func(n int, r capturedReq, w http.ResponseWriter) {
		_, _ = io.WriteString(w, claudeOKBody)
	})
	store := newFakeStore(model.AIProviderConfig{ID: ProviderAnthropic, Enabled: true, APIKey: "sk-ant-test", BaseURL: srv.URL})
	m := newTestManager(t, store, nil)
	resp, err := m.Complete(context.Background(), Request{
		Provider: ProviderAnthropic, System: "sys", Prompt: "hello", JSON: true, Task: "titles",
		Images: [][]byte{[]byte("\xff\xd8\xff\xe0jpegdata")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Model != "claude-opus-5-5" || resp.InTokens != 1000 || resp.OutTokens != 500 {
		t.Fatalf("resp = %+v", resp)
	}
	// claude-opus-5-5: $4 / $20 per 1M -> 0.004 + 0.01
	if resp.CostUSD < 0.01399 || resp.CostUSD > 0.01401 {
		t.Fatalf("cost = %v", resp.CostUSD)
	}
	r := (*reqs)[0]
	if !strings.HasPrefix(r.path, "/v1/messages") || r.key != "sk-ant-test" {
		t.Fatalf("path=%s key=%s", r.path, r.key)
	}
	if !strings.Contains(r.beta, "server-side-fallback-2026-07-01") {
		t.Fatalf("beta header = %q", r.beta)
	}
	b := r.body
	if b["fallbacks"] != "default" {
		t.Fatalf("fallbacks = %v", b["fallbacks"])
	}
	if b["model"] != "claude-opus-5-5" {
		t.Fatalf("model = %v", b["model"])
	}
	if oc, _ := b["output_config"].(map[string]any); oc["effort"] != "medium" {
		t.Fatalf("output_config = %v", b["output_config"])
	}
	for _, forbidden := range []string{"temperature", "top_p", "top_k", "thinking"} {
		if _, ok := b[forbidden]; ok {
			t.Fatalf("%s must not be sent", forbidden)
		}
	}
	msgs := b["messages"].([]any)
	if len(msgs) != 1 || msgs[0].(map[string]any)["role"] != "user" {
		t.Fatalf("messages = %v (no assistant prefill allowed)", msgs)
	}
	content := msgs[0].(map[string]any)["content"].([]any)
	if content[0].(map[string]any)["type"] != "image" || content[1].(map[string]any)["type"] != "text" {
		t.Fatalf("content order = %v", content)
	}
	src := content[0].(map[string]any)["source"].(map[string]any)
	if src["type"] != "base64" || src["media_type"] != "image/jpeg" {
		t.Fatalf("image source = %v", src)
	}
	if ev := store.usage(); len(ev) != 1 || !ev[0].OK || ev[0].Mode != "api" {
		t.Fatalf("usage = %+v", ev)
	}
}

func TestAnthropicFallbackRejectedRetriesPlain(t *testing.T) {
	srv, reqs := claudeServer(t, func(n int, r capturedReq, w http.ResponseWriter) {
		if _, ok := r.body["fallbacks"]; ok {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"type":"error","error":{"type":"invalid_request_error","message":"fallbacks: Extra inputs are not permitted"}}`)
			return
		}
		_, _ = io.WriteString(w, claudeOKBody)
	})
	store := newFakeStore(model.AIProviderConfig{ID: ProviderAnthropic, Enabled: true, APIKey: "k", BaseURL: srv.URL,
		Extra: map[string]string{"effort": "high"}})
	m := newTestManager(t, store, nil)
	if _, err := m.Complete(context.Background(), Request{Provider: ProviderAnthropic, Prompt: "x"}); err != nil {
		t.Fatal(err)
	}
	if len(*reqs) != 2 {
		t.Fatalf("requests = %d, want 2", len(*reqs))
	}
	if (*reqs)[1].beta != "" && strings.Contains((*reqs)[1].beta, "fallback") {
		t.Fatalf("plain retry still sends the beta: %q", (*reqs)[1].beta)
	}
	if oc, _ := (*reqs)[1].body["output_config"].(map[string]any); oc["effort"] != "high" {
		t.Fatalf("effort from Extra not used: %v", (*reqs)[1].body["output_config"])
	}
	// The rejection is remembered: next call goes plain directly.
	if _, err := m.Complete(context.Background(), Request{Provider: ProviderAnthropic, Prompt: "y"}); err != nil {
		t.Fatal(err)
	}
	if len(*reqs) != 3 {
		t.Fatalf("requests = %d, want 3", len(*reqs))
	}
}

func TestAnthropicRefusal(t *testing.T) {
	srv, _ := claudeServer(t, func(n int, r capturedReq, w http.ResponseWriter) {
		_, _ = io.WriteString(w, `{"id":"msg_2","type":"message","role":"assistant","model":"claude-opus-5-5","content":[],
"stop_reason":"refusal","stop_details":{"type":"refusal","category":"cyber","explanation":"declined"},
"usage":{"input_tokens":50,"output_tokens":0}}`)
	})
	store := newFakeStore(model.AIProviderConfig{ID: ProviderAnthropic, Enabled: true, APIKey: "k", BaseURL: srv.URL})
	m := newTestManager(t, store, nil)
	_, err := m.Complete(context.Background(), Request{Provider: ProviderAnthropic, Prompt: "x"})
	if !errors.Is(err, ErrRefused) || !strings.Contains(err.Error(), "cyber") {
		t.Fatalf("err = %v", err)
	}
	ev := store.usage()
	if len(ev) != 1 || ev[0].OK || ev[0].InTokens != 50 {
		t.Fatalf("usage = %+v", ev)
	}
}

func TestAnthropicNoEffortOnOldModels(t *testing.T) {
	srv, reqs := claudeServer(t, func(n int, r capturedReq, w http.ResponseWriter) {
		_, _ = io.WriteString(w, strings.Replace(claudeOKBody, "claude-opus-5-5", "claude-haiku-4-5", 1))
	})
	store := newFakeStore(model.AIProviderConfig{ID: ProviderAnthropic, Enabled: true, APIKey: "k", BaseURL: srv.URL})
	m := newTestManager(t, store, nil)
	if _, err := m.Complete(context.Background(), Request{Provider: ProviderAnthropic, Model: "claude-haiku-4-5", Prompt: "x"}); err != nil {
		t.Fatal(err)
	}
	b := (*reqs)[0].body
	if _, ok := b["output_config"]; ok {
		t.Fatal("effort must not be sent to claude-haiku-4-5")
	}
	if _, ok := b["fallbacks"]; ok {
		t.Fatal("fallbacks must not be sent to claude-haiku-4-5")
	}
}

func TestAnthropicErrorMessage(t *testing.T) {
	srv, _ := claudeServer(t, func(n int, r capturedReq, w http.ResponseWriter) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key"}}`)
	})
	store := newFakeStore(model.AIProviderConfig{ID: ProviderAnthropic, Enabled: true, APIKey: "bad", BaseURL: srv.URL})
	m := newTestManager(t, store, nil)
	_, err := m.Complete(context.Background(), Request{Provider: ProviderAnthropic, Prompt: "x"})
	var ae *APIError
	if !errors.As(err, &ae) || ae.StatusCode != 401 || ae.Message != "invalid x-api-key" {
		t.Fatalf("err = %v", err)
	}
}

func TestAnthropicListModels(t *testing.T) {
	srv, _ := claudeServer(t, func(n int, r capturedReq, w http.ResponseWriter) {
		_, _ = io.WriteString(w, `{"data":[{"id":"claude-opus-5-5","type":"model","display_name":"Claude Opus 5.5","created_at":"2026-08-01T00:00:00Z"},
{"id":"claude-sonnet-5-5","type":"model","display_name":"Claude Sonnet 5.5","created_at":"2026-08-01T00:00:00Z"}],"has_more":false,"first_id":"claude-opus-5-5","last_id":"claude-sonnet-5-5"}`)
	})
	store := newFakeStore(model.AIProviderConfig{ID: ProviderAnthropic, Enabled: true, APIKey: "k", BaseURL: srv.URL})
	m := newTestManager(t, store, nil)
	ids, err := m.ListModels(context.Background(), ProviderAnthropic)
	if err != nil || strings.Join(ids, ",") != "claude-opus-5-5,claude-sonnet-5-5" {
		t.Fatalf("ids=%v err=%v", ids, err)
	}
	// Without a key the static suggestions are returned.
	m2 := newTestManager(t, newFakeStore(), nil)
	ids, err = m2.ListModels(context.Background(), ProviderAnthropic)
	if err != nil || ids[0] != "claude-opus-5-5" {
		t.Fatalf("ids=%v err=%v", ids, err)
	}
}
