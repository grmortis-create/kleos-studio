package ai

import (
	"strings"
	"time"

	"kleos/internal/model"
)

// Provider ids. They are stored in the database and used by the UI - never
// rename them.
const (
	ProviderAnthropic  = "anthropic"
	ProviderOpenAI     = "openai"
	ProviderDeepSeek   = "deepseek"
	ProviderGemini     = "gemini"
	ProviderOpenRouter = "openrouter"
	ProviderGroq       = "groq"
	ProviderCloudflare = "cloudflare"
	ProviderMistral    = "mistral"
	ProviderOllama     = "ollama"
	ProviderCustom     = "custom"
	ProviderClaudeCLI  = "claude-cli"
	ProviderCodexCLI   = "codex-cli"
	ProviderGeminiCLI  = "gemini-cli"
)

// Provider statuses (model.AIProvider.Status).
const (
	StatusReady        = "ready"
	StatusMissingKey   = "missing_key"
	StatusNotInstalled = "not_installed"
	StatusOffline      = "offline"
	StatusError        = "error"
	StatusDisabled     = "disabled"
)

// Capabilities.
const (
	CapText   = "text"
	CapVision = "vision"
	CapJSON   = "json"
)

// driver says which transport serves a provider.
type driver int

const (
	drvAnthropic driver = iota // official Anthropic Go SDK
	drvOpenAI                  // shared OpenAI-compatible HTTP client
	drvCLI                     // local CLI process
)

// providerSpec is the static description of one provider.
type providerSpec struct {
	ID           string
	Name         string
	Vendor       string
	Kind         string // model.KindAPI | KindCLI | KindLocal
	Description  string
	Driver       driver
	NeedsKey     bool
	BaseURL      string // default base URL (API providers)
	DefaultModel string // "" = the CLI's own default
	Models       []string
	Vision       bool // provider-level vision support (refined per model by supportsVision)
	JSONMode     bool // supports response_format json_object
	DocsURL      string
	KeyURL       string
	Binary       string // CLI executable name
	Free         string // free tier: what it gives and its limits ("" = paid only)
}

// cloudflareAccountPlaceholder marks the account id the user must fill in.
const cloudflareAccountPlaceholder = "ACCOUNT_ID"

// providerOrder is the fixed display order (and the preference order when a
// caller does not name a provider).
var providerOrder = []string{
	ProviderAnthropic, ProviderOpenAI, ProviderGemini, ProviderDeepSeek, ProviderOpenRouter,
	ProviderGroq, ProviderCloudflare, ProviderMistral,
	ProviderClaudeCLI, ProviderCodexCLI, ProviderGeminiCLI, ProviderOllama, ProviderCustom,
}

var specs = map[string]providerSpec{
	ProviderAnthropic: {
		ID: ProviderAnthropic, Name: "Claude (API)", Vendor: "Anthropic", Kind: model.KindAPI,
		Description: "Claude through the official Anthropic API. Best Greek writing quality; adaptive thinking with configurable effort (Extra.effort, default medium), vision, refusal fallback enabled.",
		Driver:      drvAnthropic, NeedsKey: true, BaseURL: "https://api.anthropic.com",
		DefaultModel: "claude-opus-5-5",
		Models:       []string{"claude-opus-5-5", "claude-sonnet-5-5", "claude-haiku-5-5", "claude-fable-5-1"},
		Vision:       true, JSONMode: true,
		DocsURL: "https://platform.claude.com/docs/en/about-claude/models/overview",
		KeyURL:  "https://platform.claude.com/settings/keys",
	},
	ProviderOpenAI: {
		ID: ProviderOpenAI, Name: "OpenAI (API)", Vendor: "OpenAI", Kind: model.KindAPI,
		Description: "GPT models through the OpenAI Chat Completions API. GPT-6 Astra is the flagship; GPT-6.1 Sol is near-Astra at a fifth of the price. Vision and JSON mode.",
		Driver:      drvOpenAI, NeedsKey: true, BaseURL: "https://api.openai.com/v1",
		DefaultModel: "gpt-6-astra",
		Models:       []string{"gpt-6-astra", "gpt-6.1-sol", "gpt-6.1-terra", "gpt-6-luna", "gpt-5.5"},
		Vision:       true, JSONMode: true,
		DocsURL: "https://developers.openai.com/api/docs/models",
		KeyURL:  "https://platform.openai.com/api-keys",
	},
	ProviderDeepSeek: {
		ID: ProviderDeepSeek, Name: "DeepSeek (API)", Vendor: "DeepSeek", Kind: model.KindAPI,
		Description: "DeepSeek V4 through its OpenAI-compatible API. Very low cost; deepseek-v4-pro is text-only, deepseek-flash also reads images.",
		Driver:      drvOpenAI, NeedsKey: true, BaseURL: "https://api.deepseek.com",
		DefaultModel: "deepseek-v4-pro",
		Models:       []string{"deepseek-v4-pro", "deepseek-flash"},
		Vision:       true, JSONMode: true,
		DocsURL: "https://api-docs.deepseek.com/quick_start/pricing",
		KeyURL:  "https://platform.deepseek.com/api_keys",
	},
	ProviderGemini: {
		ID: ProviderGemini, Name: "Gemini (API)", Vendor: "Google", Kind: model.KindAPI,
		Description: "Google Gemini through its OpenAI-compatible endpoint. gemini-3.8-flash works on free AI Studio keys; gemini-4-argon (flagship) needs a paid key. Vision and JSON mode. Note: Google's terms allow only paid keys for apps used by people in the EEA, Switzerland or the UK.",
		Driver:      drvOpenAI, NeedsKey: true, BaseURL: "https://generativelanguage.googleapis.com/v1beta/openai",
		DefaultModel: "gemini-3.8-flash",
		Models:       []string{"gemini-3.8-flash", "gemini-4-argon", "gemini-3.1-pro-preview", "gemini-3.5-flash-lite"},
		Vision:       true, JSONMode: true,
		DocsURL: "https://ai.google.dev/gemini-api/docs/openai",
		KeyURL:  "https://aistudio.google.com/apikey",
	},
	ProviderOpenRouter: {
		ID: ProviderOpenRouter, Name: "OpenRouter", Vendor: "OpenRouter", Kind: model.KindAPI,
		Description: "One key for hundreds of models (vendor/model ids, e.g. anthropic/claude-opus-5.5). Cost is reported by OpenRouter per call.",
		Driver:      drvOpenAI, NeedsKey: true, BaseURL: "https://openrouter.ai/api/v1",
		DefaultModel: "openrouter/auto",
		Models: []string{"openrouter/auto", "anthropic/claude-opus-5.5", "anthropic/claude-sonnet-5.5",
			"openai/gpt-6.1-sol", "google/gemini-4-argon", "google/gemini-3.8-flash", "deepseek/deepseek-v4-pro"},
		Vision: true, JSONMode: true,
		DocsURL: "https://openrouter.ai/docs/quickstart",
		KeyURL:  "https://openrouter.ai/settings/keys",
		Free:    "Models ending in :free cost nothing: 20 requests/minute, 50 a day (1,000 a day after buying 10 credits). Some free endpoints log prompts - do not send client data to them.",
	},
	ProviderGroq: {
		ID: ProviderGroq, Name: "Groq", Vendor: "Groq", Kind: model.KindAPI,
		Description: "Very fast open-weight models (GPT-OSS 120B, Qwen 3.8) through Groq's OpenAI-compatible API. Free plan without a card. Prompts are not kept by default (up to 30 days for abuse checks; zero data retention can be switched on).",
		Driver:      drvOpenAI, NeedsKey: true, BaseURL: "https://api.groq.com/openai/v1",
		DefaultModel: "openai/gpt-oss-120b",
		Models:       []string{"openai/gpt-oss-120b", "openai/gpt-oss-20b", "qwen/qwen3.8-27b"},
		Vision:       true, JSONMode: true,
		DocsURL: "https://console.groq.com/docs/models",
		KeyURL:  "https://console.groq.com/keys",
		Free:    "Free plan, no card: per model 30 requests/minute, 1,000 a day, 200K tokens a day. qwen/qwen3.8-27b also reads images.",
	},
	ProviderCloudflare: {
		ID: ProviderCloudflare, Name: "Cloudflare Workers AI", Vendor: "Cloudflare", Kind: model.KindAPI,
		Description: "Open-weight models on Cloudflare's network (Qwen 3.8, GPT-OSS, Llama 3.3). Cloudflare does not train on your prompts and keeps no data. Put your account id into the base URL.",
		Driver:      drvOpenAI, NeedsKey: true, BaseURL: "https://api.cloudflare.com/client/v4/accounts/" + cloudflareAccountPlaceholder + "/ai/v1",
		DefaultModel: "@cf/qwen/qwen3.8-27b",
		Models:       []string{"@cf/qwen/qwen3.8-27b", "@cf/openai/gpt-oss-120b", "@cf/meta/llama-3.3-70b-instruct-fp8-fast"},
		Vision:       true, JSONMode: true,
		DocsURL: "https://developers.cloudflare.com/workers-ai/configuration/open-ai-compatibility/",
		KeyURL:  "https://dash.cloudflare.com/profile/api-tokens",
		Free:    "Workers Free plan: 10,000 Neurons a day (about 30-80 requests), reset at 00:00 UTC. API token with the Workers AI permission.",
	},
	ProviderMistral: {
		ID: ProviderMistral, Name: "Mistral", Vendor: "Mistral AI", Kind: model.KindAPI,
		Description: "Mistral's European (French) models through its OpenAI-compatible API. Mistral Medium 3.5 reads images. Free mode uses prompts to improve the models unless you turn off Admin → Privacy → Anonymous improvement data.",
		Driver:      drvOpenAI, NeedsKey: true, BaseURL: "https://api.mistral.ai/v1",
		DefaultModel: "mistral-medium-3-5",
		Models:       []string{"mistral-medium-3-5", "mistral-small-2603"},
		Vision:       true, JSONMode: true,
		DocsURL: "https://docs.mistral.ai/models",
		KeyURL:  "https://console.mistral.ai/api-keys",
		Free:    "Free mode, no card: low limits (shown in Admin → Limits). Turn off \"Anonymous improvement data\" before you send client data.",
	},
	ProviderOllama: {
		ID: ProviderOllama, Name: "Ollama (local)", Vendor: "Ollama", Kind: model.KindLocal,
		Description: "Local open-weight models served by Ollama on this machine. Free and private; quality depends on the model you pull (Greek needs a large multilingual model).",
		Driver:      drvOpenAI, NeedsKey: false, BaseURL: "http://127.0.0.1:11434/v1",
		Vision: true, JSONMode: true,
		DocsURL: "https://docs.ollama.com/api/openai-compatibility",
		KeyURL:  "https://ollama.com/download",
		Binary:  "ollama",
	},
	ProviderCustom: {
		ID: ProviderCustom, Name: "Custom (OpenAI-compatible)", Vendor: "Custom", Kind: model.KindAPI,
		Description: "Any OpenAI-compatible server (LM Studio, vLLM, LiteLLM, Together, Groq ...). Set the base URL, an optional key and the model. Set Extra.vision=true if the model reads images.",
		Driver:      drvOpenAI, NeedsKey: false,
		Vision: false, JSONMode: true,
		DocsURL: "https://platform.openai.com/docs/api-reference/chat",
	},
	ProviderClaudeCLI: {
		ID: ProviderClaudeCLI, Name: "Claude Code (CLI)", Vendor: "Anthropic", Kind: model.KindCLI,
		Description: "Uses the installed Claude Code CLI and your Claude subscription - no API key. Runs headless (print mode, JSON output) in an empty temp folder.",
		Driver:      drvCLI, Binary: "claude",
		Models:  []string{"opus", "sonnet", "haiku", "fable", "claude-opus-5-5", "claude-sonnet-5-5", "claude-haiku-5-5", "claude-fable-5-1"},
		Vision:  true,
		DocsURL: "https://code.claude.com/docs/en/cli-reference",
		KeyURL:  "https://claude.com/download",
	},
	ProviderCodexCLI: {
		ID: ProviderCodexCLI, Name: "Codex (CLI)", Vendor: "OpenAI", Kind: model.KindCLI,
		Description: "Uses the installed OpenAI Codex CLI and your ChatGPT plan - no API key. Runs `codex exec` read-only and ephemeral. Sign in once with `codex login`.",
		Driver:      drvCLI, Binary: "codex",
		Models:  []string{"gpt-6-astra", "gpt-6.1-sol", "gpt-6.1-terra", "gpt-5.5"},
		Vision:  true,
		DocsURL: "https://developers.openai.com/codex/cli",
		KeyURL:  "https://developers.openai.com/codex/cli",
	},
	ProviderGeminiCLI: {
		ID: ProviderGeminiCLI, Name: "Gemini CLI", Vendor: "Google", Kind: model.KindCLI,
		Description: "Uses the installed Gemini CLI and your Google account - no API key. Runs headless with JSON output. Sign in once by running `gemini` in a terminal.",
		Driver:      drvCLI, Binary: "gemini",
		Models:  []string{"gemini-3.1-pro-preview", "gemini-3.5-flash", "gemini-3-flash", "gemini-2.5-pro", "gemini-2.5-flash"},
		Vision:  true,
		DocsURL: "https://geminicli.com/docs/cli/headless",
		KeyURL:  "https://geminicli.com/docs/get-started/authentication",
	},
}

// spec returns the static spec of a provider.
func spec(id string) (providerSpec, bool) {
	s, ok := specs[id]
	return s, ok
}

// ProviderIDs returns all text provider ids in display order.
func ProviderIDs() []string { return append([]string(nil), providerOrder...) }

// ---------------------------------------------------------------------------
// Pricing (USD per 1M tokens). Unknown models cost 0.
// ---------------------------------------------------------------------------

type price struct {
	From time.Time // valid from (zero = always)
	In   float64
	Out  float64
}

func day(s string) time.Time {
	t, _ := time.Parse("2006-01-02", s)
	return t
}

// pricing per model id; several entries = dated price changes (ascending).
var pricing = map[string][]price{
	// Anthropic (first-party list prices, cached 2026-10).
	"claude-fable-5-1":  {{In: 10, Out: 50}},
	"claude-fable-5":    {{In: 10, Out: 50}},
	"claude-opus-5-5":   {{In: 4, Out: 20}},
	"claude-opus-5":     {{In: 5, Out: 25}},
	"claude-opus-4-8":   {{In: 5, Out: 25}},
	"claude-opus-4-7":   {{In: 5, Out: 25}},
	"claude-opus-4-6":   {{In: 5, Out: 25}},
	"claude-sonnet-5-5": {{In: 2, Out: 10}},
	"claude-sonnet-5":   {{In: 2, Out: 10}},
	"claude-sonnet-4-6": {{In: 3, Out: 15}},
	"claude-haiku-5-5":  {{In: 0.10, Out: 0.50}},
	"claude-haiku-4-5":  {{In: 1, Out: 5}},
	// OpenAI (standard tier).
	"gpt-6-astra":   {{In: 10, Out: 50}},
	"gpt-6.1-sol":   {{In: 2, Out: 10}},
	"gpt-6-sol":     {{In: 2, Out: 10}},
	"gpt-6.1-terra": {{In: 1, Out: 5}},
	"gpt-6-luna":    {{In: 0.10, Out: 0.50}},
	"gpt-5.5":       {{In: 5, Out: 30}},
	// DeepSeek (peak cache-miss rates; off-peak is half).
	"deepseek-v4-pro": {{In: 1.32, Out: 3.96}},
	"deepseek-flash":  {{In: 0.30, Out: 1.20}},
	// Google Gemini (paid tier, prompts <= 200k).
	"gemini-4-argon":         {{In: 2, Out: 10}, {From: day("2026-12-01"), In: 4, Out: 20}},
	"gemini-3.8-flash":       {{In: 0.75, Out: 3.75}, {From: day("2027-01-01"), In: 1.50, Out: 7.50}},
	"gemini-3.6-flash":       {{In: 0.75, Out: 3.75}, {From: day("2027-01-01"), In: 1.50, Out: 7.50}},
	"gemini-3.5-flash-lite":  {{In: 0.30, Out: 2.50}},
	"gemini-3.1-flash-lite":  {{In: 0.25, Out: 1.50}},
	"gemini-3.1-pro-preview": {{In: 2, Out: 12}},
	"gemini-3-flash-preview": {{In: 0.50, Out: 3}},
	"gemini-2.5-pro":         {{In: 1.25, Out: 10}},
	"gemini-2.5-flash":       {{In: 0.30, Out: 2.50}},
}

// priceFor returns the price of a model at time t (ok=false when unknown).
func priceFor(modelID string, t time.Time) (price, bool) {
	id := strings.ToLower(strings.TrimSpace(modelID))
	if i := strings.LastIndex(id, "/"); i >= 0 { // vendor/model (openrouter style)
		id = id[i+1:]
	}
	id = strings.TrimSuffix(id, ":batch")
	entries, ok := pricing[id]
	if !ok {
		// openrouter uses dots in Claude ids: claude-opus-5.5 -> claude-opus-5-5
		entries, ok = pricing[strings.ReplaceAll(id, ".", "-")]
	}
	if !ok || len(entries) == 0 {
		return price{}, false
	}
	p := entries[0]
	for _, e := range entries[1:] {
		if !t.Before(e.From) {
			p = e
		}
	}
	return p, true
}

// estimateCost estimates the cost of a call in USD (0 for unknown models).
func estimateCost(modelID string, inTokens, outTokens int, t time.Time) float64 {
	p, ok := priceFor(modelID, t)
	if !ok {
		return 0
	}
	return (float64(inTokens)*p.In + float64(outTokens)*p.Out) / 1e6
}

// supportsVision reports whether provider + model accept image input.
func (m *Manager) supportsVision(providerID, modelID string, cfg model.AIProviderConfig) bool {
	s, ok := spec(providerID)
	if !ok || !s.Vision {
		if providerID == ProviderCustom {
			return strings.EqualFold(cfg.Extra["vision"], "true")
		}
		return false
	}
	if v, ok := cfg.Extra["vision"]; ok && v != "" {
		return strings.EqualFold(v, "true")
	}
	id := strings.ToLower(modelID)
	switch providerID {
	case ProviderDeepSeek:
		return strings.Contains(id, "flash") // V4.1 Flash reads images; V4 Pro does not
	case ProviderOllama:
		return ollamaVisionModel(id)
	case ProviderGroq, ProviderCloudflare:
		return strings.Contains(id, "qwen3.8") // the Qwen 3.8 models read images, GPT-OSS and Llama do not
	case ProviderMistral:
		return strings.Contains(id, "medium") || strings.Contains(id, "ministral") || strings.Contains(id, "pixtral")
	case ProviderOpenRouter:
		if v, known := m.orVisionLookup(id); known {
			return v
		}
		return strings.HasPrefix(id, "anthropic/") || strings.HasPrefix(id, "openai/gpt-") ||
			strings.HasPrefix(id, "google/gemini") || id == "openrouter/auto"
	}
	return true
}

// ollamaVisionModel guesses vision support from a local model name.
func ollamaVisionModel(id string) bool {
	for _, k := range []string{"llava", "vision", "-vl", "vl:", "gemma3", "gemma4", "qwen2.5vl", "qwen3-vl", "minicpm-v", "moondream", "bakllava", "llama4", "mistral-small3"} {
		if strings.Contains(id, k) {
			return true
		}
	}
	return false
}
