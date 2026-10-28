package ai

import (
	"context"
	"errors"
	"strings"
	"testing"

	"kleos/internal/model"
)

func TestProvidersViewAndStatus(t *testing.T) {
	yes, no := true, false
	store := newFakeStore(
		model.AIProviderConfig{ID: ProviderAnthropic, Enabled: true, APIKey: "sk-ant-api03-abcdefgh1234WXYZ"},
		model.AIProviderConfig{ID: ProviderOpenAI, Enabled: false, APIKey: "sk-x"},
		model.AIProviderConfig{ID: ProviderCustom, Enabled: true, BaseURL: "http://127.0.0.1:1234/v1"},
	)
	m := newTestManager(t, store, map[string]detection{
		ProviderClaudeCLI: {Installed: true, Path: "/x/claude", Version: "2.1.302", LoggedIn: &yes},
		ProviderCodexCLI:  {Installed: true, Path: "/x/codex", Version: "0.145.0", LoggedIn: &no},
		ProviderGeminiCLI: {Installed: false},
		ProviderOllama:    {Installed: true, Reachable: false},
	})
	ps := m.Providers(context.Background())
	if len(ps) != 13 {
		t.Fatalf("providers = %d, want 13", len(ps))
	}
	byID := map[string]model.AIProvider{}
	for i, p := range ps {
		if p.ID != providerOrder[i] {
			t.Fatalf("order: %d = %s", i, p.ID)
		}
		byID[p.ID] = p
	}
	want := map[string]string{
		ProviderAnthropic: StatusReady, ProviderOpenAI: StatusDisabled, ProviderDeepSeek: StatusMissingKey,
		ProviderGemini: StatusMissingKey, ProviderOpenRouter: StatusMissingKey, ProviderClaudeCLI: StatusReady,
		ProviderCodexCLI: StatusError, ProviderGeminiCLI: StatusNotInstalled, ProviderOllama: StatusOffline,
		ProviderCustom: StatusMissingKey, // base URL set but no model
		ProviderGroq:   StatusMissingKey, ProviderCloudflare: StatusMissingKey, ProviderMistral: StatusMissingKey,
	}
	for id, st := range want {
		if byID[id].Status != st {
			t.Errorf("%s status = %s (%s), want %s", id, byID[id].Status, byID[id].StatusText, st)
		}
	}
	// Free providers say what their free tier gives; paid ones say nothing.
	if byID[ProviderGroq].Free == "" || byID[ProviderMistral].Free == "" || byID[ProviderAnthropic].Free != "" {
		t.Error("free tier text")
	}
	if !m.SupportsVision(ProviderGroq, "qwen/qwen3.8-27b") || m.SupportsVision(ProviderGroq, "openai/gpt-oss-120b") {
		t.Error("groq vision per model")
	}
	a := byID[ProviderAnthropic]
	if a.KeyHint != "...WXYZ" || !a.HasKey || !a.NeedsKey || a.DefaultModel != "claude-opus-5-5" || a.KeyURL == "" || a.DocsURL == "" {
		t.Fatalf("anthropic view = %+v", a)
	}
	if !contains(a.Capabilities, CapVision) || !contains(a.Capabilities, CapJSON) {
		t.Fatalf("capabilities = %v", a.Capabilities)
	}
	c := byID[ProviderClaudeCLI]
	if !c.Installed || c.Version != "2.1.302" || c.Path != "/x/claude" || c.NeedsKey || c.Kind != model.KindCLI {
		t.Fatalf("claude-cli view = %+v", c)
	}
	if byID[ProviderCodexCLI].StatusText == "" {
		t.Fatal("codex-cli should explain how to sign in")
	}
	if byID[ProviderOllama].Kind != model.KindLocal || byID[ProviderDeepSeek].BaseURL != "https://api.deepseek.com" {
		t.Fatal("unexpected kind / base URL")
	}
	if _, ok := m.Provider(context.Background(), "nope"); ok {
		t.Fatal("unknown provider must not be found")
	}
}

func TestConfigureMerge(t *testing.T) {
	store := newFakeStore()
	m := newTestManager(t, store, nil)
	ctx := context.Background()

	// A new key enables the provider even if Enabled was not sent.
	if err := m.Configure(model.AIProviderConfig{ID: ProviderDeepSeek, APIKey: " sk-deep-1234 ", Extra: map[string]string{"effort": "high"}}); err != nil {
		t.Fatal(err)
	}
	p, _ := m.Provider(ctx, ProviderDeepSeek)
	if !p.Enabled || !p.HasKey || p.KeyHint != "...1234" || p.Status != StatusReady {
		t.Fatalf("after set: %+v", p)
	}
	// Empty key keeps the stored one; Extra merges.
	if err := m.Configure(model.AIProviderConfig{ID: ProviderDeepSeek, Enabled: true, DefaultModel: "deepseek-flash", Extra: map[string]string{"vision": "true"}}); err != nil {
		t.Fatal(err)
	}
	cfg := store.cfgs[ProviderDeepSeek]
	if cfg.APIKey != "sk-deep-1234" || cfg.DefaultModel != "deepseek-flash" || cfg.Extra["effort"] != "high" || cfg.Extra["vision"] != "true" {
		t.Fatalf("merged cfg = %+v", cfg)
	}
	// "-" clears; Extra "" removes a key.
	if err := m.Configure(model.AIProviderConfig{ID: ProviderDeepSeek, Enabled: true, APIKey: "-", DefaultModel: "-", Extra: map[string]string{"effort": ""}}); err != nil {
		t.Fatal(err)
	}
	cfg = store.cfgs[ProviderDeepSeek]
	if cfg.APIKey != "" || cfg.DefaultModel != "" || cfg.Extra["effort"] != "" {
		t.Fatalf("cleared cfg = %+v", cfg)
	}
	p, _ = m.Provider(ctx, ProviderDeepSeek)
	if p.Status != StatusMissingKey || p.DefaultModel != "deepseek-v4-pro" {
		t.Fatalf("after clear: %+v", p)
	}
	// Disable.
	if err := m.Configure(model.AIProviderConfig{ID: ProviderDeepSeek, Enabled: false}); err != nil {
		t.Fatal(err)
	}
	if p, _ = m.Provider(ctx, ProviderDeepSeek); p.Status != StatusDisabled {
		t.Fatalf("status = %s", p.Status)
	}
	// Validation.
	if err := m.Configure(model.AIProviderConfig{ID: "nope"}); err == nil {
		t.Fatal("unknown provider must fail")
	}
	if err := m.Configure(model.AIProviderConfig{ID: ProviderCustom, BaseURL: "ftp://x"}); err == nil {
		t.Fatal("invalid base URL must fail")
	}
	if err := m.Configure(model.AIProviderConfig{ID: ProviderClaudeCLI, Command: "claude & calc"}); err == nil {
		t.Fatal("unsafe command must fail")
	}
}

func TestDisabledProviderIsNotCalled(t *testing.T) {
	store := newFakeStore(model.AIProviderConfig{ID: ProviderOpenAI, Enabled: false, APIKey: "k"})
	m := newTestManager(t, store, nil)
	_, err := m.Complete(context.Background(), Request{Provider: ProviderOpenAI, Prompt: "x"})
	if !errors.Is(err, ErrNotConfigured) || len(store.usage()) != 0 {
		t.Fatalf("err=%v usage=%d", err, len(store.usage()))
	}
}

func TestResolveDefaultProvider(t *testing.T) {
	store := newFakeStore(model.AIProviderConfig{ID: ProviderGemini, Enabled: true, APIKey: "k"})
	m := newTestManager(t, store, nil)
	id, err := m.resolveProvider(context.Background(), "")
	if err != nil || id != ProviderGemini {
		t.Fatalf("id=%s err=%v", id, err)
	}
	m2 := newTestManager(t, newFakeStore(), nil)
	if _, err := m2.resolveProvider(context.Background(), ""); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("err = %v", err)
	}
}

func TestPricing(t *testing.T) {
	tests := []struct {
		model   string
		in, out int
		want    float64
	}{
		{"claude-opus-5-5", 1_000_000, 1_000_000, 24},
		{"claude-haiku-5-5", 1_000_000, 0, 0.10},
		{"anthropic/claude-sonnet-5.5", 1_000_000, 1_000_000, 12},
		{"gpt-6-astra", 1_000_000, 1_000_000, 60},
		{"deepseek-v4-pro", 1_000_000, 1_000_000, 5.28},
		{"unknown-model", 1_000_000, 1_000_000, 0},
	}
	now := day("2026-10-27")
	for _, tc := range tests {
		got := estimateCost(tc.model, tc.in, tc.out, now)
		if got < tc.want-1e-9 || got > tc.want+1e-9 {
			t.Errorf("%s: cost %v want %v", tc.model, got, tc.want)
		}
	}
	// Dated price change.
	if p, _ := priceFor("gemini-4-argon", day("2026-12-02")); p.In != 4 {
		t.Errorf("argon December price = %v", p.In)
	}
	if p, _ := priceFor("gemini-4-argon", day("2026-11-30")); p.In != 2 {
		t.Errorf("argon November price = %v", p.In)
	}
}

func TestSupportsVision(t *testing.T) {
	m := newTestManager(t, newFakeStore(), nil)
	cases := []struct {
		provider, model string
		want            bool
	}{
		{ProviderAnthropic, "claude-opus-5-5", true},
		{ProviderDeepSeek, "deepseek-v4-pro", false},
		{ProviderDeepSeek, "deepseek-flash", true},
		{ProviderOllama, "llama3.2:latest", false},
		{ProviderOllama, "qwen2.5vl:7b", true},
		{ProviderOpenRouter, "anthropic/claude-opus-5.5", true},
		{ProviderOpenRouter, "deepseek/deepseek-v4-pro", false},
		{ProviderCustom, "x", false},
		{ProviderClaudeCLI, "", true},
	}
	for _, c := range cases {
		if got := m.SupportsVision(c.provider, c.model); got != c.want {
			t.Errorf("%s/%s vision = %v", c.provider, c.model, got)
		}
	}
}

func TestKeyHint(t *testing.T) {
	for in, want := range map[string]string{"": "", "abc": "...bc", "sk-1234567890": "...7890"} {
		if got := keyHint(in); got != want {
			t.Errorf("keyHint(%q) = %q want %q", in, got, want)
		}
	}
}

func TestCloudflareNeedsAccountID(t *testing.T) {
	store := newFakeStore(model.AIProviderConfig{ID: ProviderCloudflare, Enabled: true, APIKey: "cf-token"})
	m := newTestManager(t, store, map[string]detection{})
	p, _ := m.Provider(context.Background(), ProviderCloudflare)
	if p.Status != StatusMissingKey || !strings.Contains(p.StatusText, "account id") {
		t.Fatalf("status %s %q", p.Status, p.StatusText)
	}
	if _, err := m.Complete(context.Background(), Request{Provider: ProviderCloudflare, Prompt: "hi"}); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("Complete = %v", err)
	}
}

func TestGroqLimits(t *testing.T) {
	p := oaiChatParams{Model: "openai/gpt-oss-120b", MaxTokens: 16000}
	groqLimits(&p, Request{Prompt: strings.Repeat("λέξη ", 2000)}) // 10,000 characters
	if p.MaxTokens >= groqTPM-3000 || p.MaxTokens < 1024 {
		t.Fatalf("max tokens %d must leave room for the prompt", p.MaxTokens)
	}
	if p.ReasoningEffort != "low" {
		t.Fatalf("effort %q", p.ReasoningEffort)
	}
	q := oaiChatParams{Model: "qwen/qwen3.8-27b", MaxTokens: 500, ReasoningEffort: "high"}
	groqLimits(&q, Request{Prompt: "short"})
	if q.MaxTokens != 500 || q.ReasoningEffort != "high" {
		t.Fatalf("small requests and a chosen effort stay as they are: %+v", q)
	}
}
