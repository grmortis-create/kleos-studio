// Package ai connects ViewForge to text LLMs - through their HTTP APIs
// (Anthropic Claude, OpenAI, DeepSeek, Google Gemini, OpenRouter, Ollama,
// any OpenAI-compatible server) and through their local CLIs (Claude Code,
// OpenAI Codex, Gemini CLI) - and runs the optimization tasks.
//
// Every call (API or CLI, success or failure) is recorded as a
// model.AIUsageEvent through the Store with tokens, an estimated cost and the
// latency. Image generation lives in internal/creative.
package ai

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"kleos/internal/model"
)

// ErrNotConfigured is returned when a provider has no key / is not installed.
var ErrNotConfigured = errors.New("ai: provider not configured")

// Store persists provider configs and usage. Implemented by internal/store.
type Store interface {
	LoadProviderConfigs() (map[string]model.AIProviderConfig, error)
	SaveProviderConfig(cfg model.AIProviderConfig) error
	RecordUsage(ev model.AIUsageEvent) error
}

// Manager owns all text providers. Safe for concurrent use.
type Manager struct {
	store      Store
	httpClient *http.Client
	cliTimeout time.Duration

	mu         sync.RWMutex
	cfgCache   map[string]model.AIProviderConfig
	det        map[string]detection
	tests      map[string]testRecord
	noFallback map[string]bool // Claude models whose fallback beta was rejected
	orVision   map[string]bool // openrouter model -> accepts images (from /models)
	sems       map[string]chan struct{}

	detectOnce sync.Once
	detected   chan struct{} // closed after the first detection
	detectMu   sync.Mutex    // serializes Detect runs
}

type testRecord struct {
	At  time.Time
	OK  bool
	Ms  int
	Msg string
}

// NewManager creates the manager and detects installed CLIs / local servers
// in the background (Providers waits briefly for the first detection).
func NewManager(store Store) *Manager {
	m := newManager(store)
	go m.Detect(context.Background())
	return m
}

func newManager(store Store) *Manager {
	m := &Manager{
		store: store,
		httpClient: &http.Client{
			Transport: &http.Transport{
				Proxy:                 http.ProxyFromEnvironment,
				DialContext:           (&net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
				ForceAttemptHTTP2:     true,
				MaxIdleConns:          32,
				IdleConnTimeout:       90 * time.Second,
				TLSHandshakeTimeout:   15 * time.Second,
				ResponseHeaderTimeout: 180 * time.Second,
			},
		},
		cfgCache:   map[string]model.AIProviderConfig{},
		det:        map[string]detection{},
		tests:      map[string]testRecord{},
		noFallback: map[string]bool{},
		orVision:   map[string]bool{},
		sems:       map[string]chan struct{}{},
		detected:   make(chan struct{}),
	}
	for id, s := range specs {
		n := 6 // concurrent API calls per provider
		switch s.Kind {
		case model.KindCLI:
			n = 2 // heavy local processes
		case model.KindLocal:
			n = 1 // one local model at a time
		}
		m.sems[id] = make(chan struct{}, n)
	}
	return m
}

// providerConfig is a stored config plus whether it exists in the store.
type providerConfig struct {
	model.AIProviderConfig
	Stored bool
}

// loadConfigs reads all configs (falling back to the last good copy).
func (m *Manager) loadConfigs() map[string]model.AIProviderConfig {
	if m.store == nil {
		m.mu.RLock()
		defer m.mu.RUnlock()
		return cloneCfgs(m.cfgCache)
	}
	cfgs, err := m.store.LoadProviderConfigs()
	m.mu.Lock()
	defer m.mu.Unlock()
	if err != nil || cfgs == nil {
		return cloneCfgs(m.cfgCache)
	}
	m.cfgCache = cloneCfgs(cfgs)
	return cfgs
}

func cloneCfgs(in map[string]model.AIProviderConfig) map[string]model.AIProviderConfig {
	out := make(map[string]model.AIProviderConfig, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// config returns the effective config of one provider. A provider that was
// never configured is enabled by default.
func (m *Manager) config(id string) providerConfig {
	c, ok := m.loadConfigs()[id]
	if !ok {
		return providerConfig{AIProviderConfig: model.AIProviderConfig{ID: id, Enabled: true}}
	}
	c.ID = id
	return providerConfig{AIProviderConfig: c, Stored: true}
}

func (c providerConfig) baseURL(s providerSpec) string {
	u := strings.TrimSpace(c.BaseURL)
	if u == "" {
		u = s.BaseURL
	}
	return strings.TrimRight(u, "/")
}

func (m *Manager) detection(id string) detection {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.det[id]
}

// waitDetected waits for the first detection (bounded).
func (m *Manager) waitDetected(ctx context.Context, max time.Duration) {
	t := time.NewTimer(max)
	defer t.Stop()
	select {
	case <-m.detected:
	case <-ctx.Done():
	case <-t.C:
	}
}

// Providers returns all text providers with masked secrets and live status.
func (m *Manager) Providers(ctx context.Context) []model.AIProvider {
	m.waitDetected(ctx, 15*time.Second)
	cfgs := m.loadConfigs()
	out := make([]model.AIProvider, 0, len(providerOrder))
	for _, id := range providerOrder {
		c, ok := cfgs[id]
		pc := providerConfig{AIProviderConfig: model.AIProviderConfig{ID: id, Enabled: true}}
		if ok {
			c.ID = id
			pc = providerConfig{AIProviderConfig: c, Stored: true}
		}
		out = append(out, m.view(id, pc))
	}
	return out
}

// Provider returns one provider.
func (m *Manager) Provider(ctx context.Context, id string) (model.AIProvider, bool) {
	if _, ok := spec(id); !ok {
		return model.AIProvider{}, false
	}
	m.waitDetected(ctx, 15*time.Second)
	return m.view(id, m.config(id)), true
}

// view builds the public (masked) view of one provider.
func (m *Manager) view(id string, cfg providerConfig) model.AIProvider {
	s := specs[id]
	det := m.detection(id)
	p := model.AIProvider{
		ID: id, Name: s.Name, Vendor: s.Vendor, Kind: s.Kind, Description: s.Description,
		Enabled:      cfg.Enabled,
		NeedsKey:     s.NeedsKey,
		HasKey:       cfg.APIKey != "",
		KeyHint:      keyHint(cfg.APIKey),
		DefaultModel: firstNonEmpty(cfg.DefaultModel, s.DefaultModel),
		Models:       append([]string(nil), s.Models...),
		Capabilities: []string{CapText},
		DocsURL:      s.DocsURL,
		KeyURL:       s.KeyURL,
		Free:         s.Free,
	}
	if s.Driver != drvCLI {
		p.BaseURL = cfg.baseURL(s)
	}
	if s.Vision || strings.EqualFold(cfg.Extra["vision"], "true") {
		p.Capabilities = append(p.Capabilities, CapVision)
	}
	if s.JSONMode || s.Driver == drvAnthropic {
		p.Capabilities = append(p.Capabilities, CapJSON)
	}
	if id == ProviderOllama {
		p.Models = append([]string(nil), det.Models...)
		if p.DefaultModel == "" && len(det.Models) > 0 {
			p.DefaultModel = det.Models[0]
		}
	}
	if id == ProviderCustom && cfg.DefaultModel != "" {
		p.Models = []string{cfg.DefaultModel}
	}
	if s.Kind == model.KindCLI || id == ProviderOllama {
		p.Installed, p.Version, p.Path = det.Installed, det.Version, det.Path
	}

	// Status.
	switch {
	case !cfg.Enabled:
		p.Status, p.StatusText = StatusDisabled, "Disabled in settings."
	case s.Kind == model.KindCLI:
		switch {
		case !det.Installed:
			p.Status, p.StatusText = StatusNotInstalled, s.Binary+" was not found on this machine."
			if det.At.IsZero() {
				p.StatusText = "Detecting..."
			}
		case det.LoggedIn != nil && !*det.LoggedIn:
			p.Status, p.StatusText = StatusError, loginHint(id)
		default:
			p.Status, p.StatusText = StatusReady, "Installed "+det.Version
		}
	case id == ProviderOllama:
		switch {
		case det.Reachable && len(det.Models) > 0:
			p.Status, p.StatusText = StatusReady, fmt.Sprintf("%d local models", len(det.Models))
		case det.Reachable:
			p.Status, p.StatusText = StatusError, "Ollama is running but has no models - run `ollama pull <model>`."
		case det.Installed:
			p.Status, p.StatusText = StatusOffline, "Ollama is installed but not running - start it with `ollama serve`."
		default:
			p.Status, p.StatusText = StatusNotInstalled, "Ollama was not found (install it or set the base URL of a remote Ollama)."
			if det.At.IsZero() {
				p.StatusText = "Detecting..."
			}
		}
	case id == ProviderCustom:
		switch {
		case strings.TrimSpace(cfg.BaseURL) == "":
			p.Status, p.StatusText = StatusMissingKey, "Set the base URL of your OpenAI-compatible server."
		case cfg.DefaultModel == "":
			p.Status, p.StatusText = StatusMissingKey, "Set the model id."
		default:
			p.Status = StatusReady
		}
	default:
		if s.NeedsKey && cfg.APIKey == "" {
			p.Status, p.StatusText = StatusMissingKey, "Add an API key."
		} else if strings.Contains(p.BaseURL, cloudflareAccountPlaceholder) {
			p.Status, p.StatusText = StatusMissingKey, "Put your Cloudflare account id into the base URL (in place of ACCOUNT_ID)."
		} else {
			p.Status = StatusReady
		}
	}

	m.mu.RLock()
	tr, tested := m.tests[id]
	m.mu.RUnlock()
	if tested {
		at := tr.At
		p.LastTestAt, p.LastTestOK, p.LastTestMs = &at, tr.OK, tr.Ms
		if !tr.OK && p.Status == StatusReady {
			p.Status, p.StatusText = StatusError, tr.Msg
		}
	}
	return p
}

// keyHint masks a key as "...last4".
func keyHint(key string) string {
	key = strings.TrimSpace(key)
	if key == "" {
		return ""
	}
	r := []rune(key)
	if len(r) <= 8 {
		return "..." + string(r[len(r)-min(2, len(r)):])
	}
	return "..." + string(r[len(r)-4:])
}

// Configure merges and saves a provider config. An empty APIKey keeps the
// stored key; the value "-" clears it. The same rule applies to BaseURL,
// DefaultModel and Command ("" keeps, "-" clears); Extra keys are merged
// (a value of "" or "-" removes the key). Enabled is taken from cfg, except
// that saving a new key also enables the provider.
func (m *Manager) Configure(cfg model.AIProviderConfig) error {
	id := strings.TrimSpace(cfg.ID)
	if _, ok := spec(id); !ok {
		return fmt.Errorf("ai: unknown provider %q", cfg.ID)
	}
	cur := m.config(id)
	next := cur.AIProviderConfig
	next.ID = id
	next.Enabled = cfg.Enabled
	merge := func(dst *string, v string) {
		switch v = strings.TrimSpace(v); v {
		case "":
		case "-":
			*dst = ""
		default:
			*dst = v
		}
	}
	merge(&next.APIKey, cfg.APIKey)
	merge(&next.BaseURL, cfg.BaseURL)
	merge(&next.DefaultModel, cfg.DefaultModel)
	merge(&next.Command, cfg.Command)
	if k := strings.TrimSpace(cfg.APIKey); k != "" && k != "-" {
		next.Enabled = true
	}
	if len(cfg.Extra) > 0 {
		ex := map[string]string{}
		for k, v := range next.Extra {
			ex[k] = v
		}
		for k, v := range cfg.Extra {
			if v == "" || v == "-" {
				delete(ex, k)
			} else {
				ex[k] = v
			}
		}
		next.Extra = ex
	}
	if next.BaseURL != "" {
		u, err := url.Parse(next.BaseURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("ai: invalid base URL %q", next.BaseURL)
		}
	}
	if next.Command != "" && !safeArg(next.Command) {
		return fmt.Errorf("ai: invalid command path %q", next.Command)
	}
	if m.store != nil {
		if err := m.store.SaveProviderConfig(next); err != nil {
			return fmt.Errorf("ai: save provider %s: %w", id, err)
		}
	}
	m.mu.Lock()
	m.cfgCache[id] = next
	delete(m.tests, id) // the last test no longer describes this config
	m.mu.Unlock()
	if s := specs[id]; s.Kind == model.KindCLI || id == ProviderOllama {
		if cur.Command != next.Command || cur.BaseURL != next.BaseURL {
			go m.detectOne(context.Background(), id, providerConfig{AIProviderConfig: next, Stored: true})
		}
	}
	return nil
}

// TestResult is the result of a connection test.
type TestResult struct {
	OK        bool   `json:"ok"`
	LatencyMs int    `json:"latencyMs"`
	Model     string `json:"model"`
	Message   string `json:"message"`
}

// Test sends a tiny prompt to the provider.
func (m *Manager) Test(ctx context.Context, id string) TestResult {
	if _, ok := spec(id); !ok {
		return TestResult{Message: fmt.Sprintf("unknown provider %q", id)}
	}
	start := time.Now()
	resp, err := m.Complete(ctx, Request{
		Provider:  id,
		System:    "You are a connectivity check. Answer with the single word OK.",
		Prompt:    "Reply with OK",
		MaxTokens: 2048,
		Task:      "test",
	})
	tr := TestResult{LatencyMs: int(time.Since(start).Milliseconds())}
	if err != nil {
		tr.Message = err.Error()
	} else {
		tr.OK = true
		tr.Model = resp.Model
		tr.LatencyMs = resp.LatencyMs
		tr.Message = firstLine(resp.Text)
	}
	m.mu.Lock()
	m.tests[id] = testRecord{At: time.Now(), OK: tr.OK, Ms: tr.LatencyMs, Msg: tr.Message}
	m.mu.Unlock()
	return tr
}

// ListModels returns the models the provider offers (live when possible).
// When the live listing fails, the static suggestions are returned together
// with the error.
func (m *Manager) ListModels(ctx context.Context, id string) ([]string, error) {
	s, ok := spec(id)
	if !ok {
		return nil, fmt.Errorf("ai: unknown provider %q", id)
	}
	cfg := m.config(id)
	static := append([]string(nil), s.Models...)
	switch {
	case id == ProviderAnthropic:
		if cfg.APIKey == "" {
			return static, nil
		}
		ids, err := m.listAnthropicModels(ctx, cfg)
		if err != nil {
			return static, err
		}
		return ids, nil
	case id == ProviderOllama:
		d := m.detectOllama(ctx, cfg)
		m.mu.Lock()
		m.det[id] = d
		m.mu.Unlock()
		if !d.Reachable {
			return nil, fmt.Errorf("ai: ollama is not reachable at %s", ollamaRoot(cfg))
		}
		return d.Models, nil
	case s.Driver == drvOpenAI:
		if s.NeedsKey && cfg.APIKey == "" && id != ProviderOpenRouter {
			return static, nil
		}
		if id == ProviderCustom && cfg.BaseURL == "" {
			return nil, fmt.Errorf("%w: custom provider has no base URL", ErrNotConfigured)
		}
		list, err := m.oai(id, cfg).listModels(ctx)
		if err != nil {
			return static, err
		}
		ids := make([]string, 0, len(list))
		vis := map[string]bool{}
		for _, mo := range list {
			if id == ProviderOpenRouter && mo.Architecture != nil {
				if !contains(mo.Architecture.OutputModalities, "text") && len(mo.Architecture.OutputModalities) > 0 {
					continue
				}
				vis[strings.ToLower(mo.ID)] = contains(mo.Architecture.InputModalities, "image")
			}
			if chatModelFilter(id, mo.ID) {
				ids = append(ids, mo.ID)
			}
		}
		if len(vis) > 0 {
			m.mu.Lock()
			m.orVision = vis
			m.mu.Unlock()
		}
		return ids, nil
	}
	return static, nil // CLIs: suggestions (each CLI also accepts its own aliases)
}

func (m *Manager) orVisionLookup(id string) (bool, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	v, ok := m.orVision[id]
	return v, ok
}

func (m *Manager) fallbackRejected(modelID string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.noFallback[modelID]
}

func (m *Manager) markFallbackRejected(modelID string) {
	m.mu.Lock()
	m.noFallback[modelID] = true
	m.mu.Unlock()
}

// Detect re-detects CLIs and local servers (claude, codex, gemini, ollama).
func (m *Manager) Detect(ctx context.Context) {
	m.detectMu.Lock()
	defer m.detectMu.Unlock()
	cfgs := m.loadConfigs()
	var wg sync.WaitGroup
	for _, id := range []string{ProviderClaudeCLI, ProviderCodexCLI, ProviderGeminiCLI, ProviderOllama} {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			m.detectOne(ctx, id, providerConfig{AIProviderConfig: cfgs[id]})
		}(id)
	}
	wg.Wait()
	m.detectOnce.Do(func() { close(m.detected) })
}

func (m *Manager) detectOne(ctx context.Context, id string, cfg providerConfig) {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	var d detection
	if id == ProviderOllama {
		d = m.detectOllama(ctx, cfg)
	} else {
		d = detectCLI(ctx, id, cfg.Command)
	}
	m.mu.Lock()
	m.det[id] = d
	m.mu.Unlock()
}

// ollamaRoot returns the server root (without /v1).
func ollamaRoot(cfg providerConfig) string {
	u := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if u == "" {
		u = strings.TrimSuffix(specs[ProviderOllama].BaseURL, "/v1")
	}
	return strings.TrimSuffix(u, "/v1")
}

// detectOllama asks the Ollama server for its version and pulled models.
func (m *Manager) detectOllama(ctx context.Context, cfg providerConfig) detection {
	d := detection{At: time.Now()}
	if p, err := findBinary("ollama", cfg.Command); err == nil {
		d.Installed, d.Path = true, p
	}
	root := ollamaRoot(cfg)
	get := func(path string, v any) error {
		cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(cctx, http.MethodGet, root+path, nil)
		if err != nil {
			return err
		}
		resp, err := m.httpClient.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("HTTP %d", resp.StatusCode)
		}
		return json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(v)
	}
	var tags struct {
		Models []struct {
			Name  string `json:"name"`
			Model string `json:"model"`
		} `json:"models"`
	}
	if err := get("/api/tags", &tags); err != nil {
		d.Note = err.Error()
		return d
	}
	d.Reachable, d.Installed = true, true
	for _, t := range tags.Models {
		d.Models = append(d.Models, firstNonEmpty(t.Name, t.Model))
	}
	sort.Strings(d.Models)
	var ver struct {
		Version string `json:"version"`
	}
	if get("/api/version", &ver) == nil {
		d.Version = ver.Version
	}
	return d
}

// Request is a raw completion request.
type Request struct {
	Provider  string
	Model     string
	System    string
	Prompt    string
	Images    [][]byte // JPEG/PNG inputs for vision-capable providers
	JSON      bool     // ask for a single JSON object
	MaxTokens int
	Task      string // for usage accounting
	User      string
}

// Response is a raw completion response.
type Response struct {
	Text      string  `json:"text"`
	Provider  string  `json:"provider"`
	Model     string  `json:"model"`
	Mode      string  `json:"mode"` // api | cli | local
	InTokens  int     `json:"inTokens"`
	OutTokens int     `json:"outTokens"`
	CostUSD   float64 `json:"costUsd"`
	LatencyMs int     `json:"latencyMs"`
}

// callResult is what a driver returns.
type callResult struct {
	Text         string
	Model        string
	InTokens     int
	OutTokens    int
	Cost         float64
	CostReported bool // cost came from the provider / CLI
}

func modeOf(s providerSpec) string {
	switch s.Kind {
	case model.KindCLI:
		return "cli"
	case model.KindLocal:
		return "local"
	}
	return "api"
}

// resolveProvider picks req.Provider or the first ready provider.
func (m *Manager) resolveProvider(ctx context.Context, id string) (string, error) {
	if id != "" {
		if _, ok := spec(id); !ok {
			return "", fmt.Errorf("ai: unknown provider %q", id)
		}
		return id, nil
	}
	m.waitDetected(ctx, 15*time.Second)
	for _, p := range m.Providers(ctx) {
		if p.Status == StatusReady {
			return p.ID, nil
		}
	}
	return "", fmt.Errorf("%w: no AI provider is ready (add an API key or install a CLI)", ErrNotConfigured)
}

// SupportsVision reports whether the provider (with the given or default
// model) accepts images.
func (m *Manager) SupportsVision(providerID, modelID string) bool {
	s, ok := spec(providerID)
	if !ok {
		return false
	}
	cfg := m.config(providerID)
	return m.supportsVision(providerID, firstNonEmpty(modelID, cfg.DefaultModel, s.DefaultModel), cfg.AIProviderConfig)
}

// Complete runs one completion and records usage.
func (m *Manager) Complete(ctx context.Context, req Request) (*Response, error) {
	id, err := m.resolveProvider(ctx, req.Provider)
	if err != nil {
		return nil, err
	}
	s := specs[id]
	cfg := m.config(id)
	if !cfg.Enabled {
		return nil, fmt.Errorf("%w: %s is disabled", ErrNotConfigured, id)
	}
	modelID := firstNonEmpty(strings.TrimSpace(req.Model), cfg.DefaultModel, s.DefaultModel)

	// Pre-flight checks (no call is made, nothing is recorded).
	switch {
	case s.NeedsKey && cfg.APIKey == "":
		return nil, fmt.Errorf("%w: %s has no API key", ErrNotConfigured, id)
	case strings.Contains(cfg.baseURL(s), cloudflareAccountPlaceholder):
		return nil, fmt.Errorf("%w: put your Cloudflare account id into the base URL", ErrNotConfigured)
	case id == ProviderCustom && strings.TrimSpace(cfg.BaseURL) == "":
		return nil, fmt.Errorf("%w: custom provider has no base URL", ErrNotConfigured)
	case id == ProviderCustom && modelID == "":
		return nil, fmt.Errorf("%w: custom provider has no model", ErrNotConfigured)
	case id == ProviderOllama && modelID == "":
		d := m.detection(id)
		if !d.Reachable {
			d = m.detectOllama(ctx, cfg)
		}
		if len(d.Models) == 0 {
			return nil, fmt.Errorf("%w: no local Ollama model available", ErrNotConfigured)
		}
		modelID = d.Models[0]
	case s.Kind == model.KindCLI:
		d := m.detection(id)
		if d.At.IsZero() || !d.Installed {
			m.detectOne(ctx, id, cfg)
			d = m.detection(id)
		}
		if !d.Installed {
			return nil, fmt.Errorf("%w: %s is not installed", ErrNotConfigured, s.Binary)
		}
		if d.LoggedIn != nil && !*d.LoggedIn {
			// Re-check: the user may have signed in since detection.
			if li := loginState(ctx, id, d.Path); li == nil || !*li {
				return nil, fmt.Errorf("%w: %s", ErrNotConfigured, loginHint(id))
			}
			m.detectOne(ctx, id, cfg)
		}
	}
	if !m.supportsVision(id, modelID, cfg.AIProviderConfig) {
		req.Images = nil
	}

	// Bounded concurrency per provider.
	sem := m.sems[id]
	select {
	case sem <- struct{}{}:
		defer func() { <-sem }()
	case <-ctx.Done():
		return nil, fmt.Errorf("ai: %s: %w", id, ctx.Err())
	}

	start := time.Now()
	var res *callResult
	switch s.Driver {
	case drvAnthropic:
		res, err = m.completeAnthropic(ctx, cfg, req, modelID)
	case drvOpenAI:
		res, err = m.completeOpenAI(ctx, id, cfg, req, modelID)
	case drvCLI:
		res, err = m.completeCLI(ctx, id, cfg, req, modelID)
	}
	latency := int(time.Since(start).Milliseconds())

	resp := &Response{Provider: id, Model: modelID, Mode: modeOf(s), LatencyMs: latency}
	if res != nil {
		resp.Text = res.Text
		resp.Model = firstNonEmpty(res.Model, modelID)
		resp.InTokens, resp.OutTokens = res.InTokens, res.OutTokens
		switch {
		case res.CostReported || res.Cost > 0:
			resp.CostUSD = res.Cost
		case s.Kind != model.KindCLI && s.Kind != model.KindLocal:
			resp.CostUSD = estimateCost(resp.Model, res.InTokens, res.OutTokens, time.Now())
		}
	}
	ev := model.AIUsageEvent{
		At: start.UTC(), Provider: id, Model: resp.Model, Task: firstNonEmpty(req.Task, "complete"),
		Mode: resp.Mode, InTokens: resp.InTokens, OutTokens: resp.OutTokens,
		CostUSD: resp.CostUSD, LatencyMs: latency, OK: err == nil, User: req.User,
	}
	if err != nil {
		ev.Error = truncate(err.Error(), 500)
	}
	m.recordUsage(ev)
	if err != nil {
		if s.Kind == model.KindCLI && isLoginError(err) {
			m.markSignedOut(id)
			return nil, fmt.Errorf("%w: %s (%s)", ErrNotConfigured, loginHint(id), truncate(err.Error(), 200))
		}
		return nil, err
	}
	return resp, nil
}

// isLoginError reports an error of a CLI whose login is missing or expired.
func isLoginError(err error) bool {
	low := strings.ToLower(err.Error())
	for _, w := range []string{"failed to authenticate", "auth login", "not logged in", "please run /login", "oauth token has expired", "invalid api key", "login reached its time limit"} {
		if strings.Contains(low, w) {
			return true
		}
	}
	return false
}

// markSignedOut notes that a CLI is not signed in. The AI Hub shows it, and the
// next call checks the login again first.
func (m *Manager) markSignedOut(id string) {
	no := false
	m.mu.Lock()
	defer m.mu.Unlock()
	d := m.det[id]
	d.LoggedIn = &no
	m.det[id] = d
}

func (m *Manager) recordUsage(ev model.AIUsageEvent) {
	if m.store == nil {
		return
	}
	_ = m.store.RecordUsage(ev) // accounting must never fail a generation
}

// oai builds the OpenAI-compatible client for a provider.
func (m *Manager) oai(id string, cfg providerConfig) *oaiClient {
	s := specs[id]
	base := cfg.baseURL(s)
	if id == ProviderOllama {
		base = ollamaRoot(cfg) + "/v1"
	}
	c := &oaiClient{
		provider: id, baseURL: base, apiKey: cfg.APIKey, http: m.httpClient,
		maxRetries: 3, baseBackoff: time.Second, timeout: 120 * time.Second,
	}
	if id == ProviderOpenRouter {
		c.headers = map[string]string{"X-Title": "ViewForge", "HTTP-Referer": "https://github.com/kleos-studio"}
	}
	if id == ProviderOllama {
		c.timeout = 300 * time.Second // local models can be slow on CPU
		c.maxRetries = 1
	}
	return c
}

// completeOpenAI runs one call through the shared OpenAI-compatible client.
func (m *Manager) completeOpenAI(ctx context.Context, id string, cfg providerConfig, req Request, modelID string) (*callResult, error) {
	s := specs[id]
	p := oaiChatParams{
		Model: modelID, System: req.System, Prompt: req.Prompt, Images: req.Images,
		JSON: req.JSON && s.JSONMode, MaxTokens: req.MaxTokens,
	}
	if p.MaxTokens <= 0 && id != ProviderOllama && id != ProviderCustom {
		p.MaxTokens = 16000 // includes reasoning tokens on thinking models
	}
	if id == ProviderOpenAI {
		p.MaxTokensField = "max_completion_tokens"
	}
	if e := strings.TrimSpace(firstNonEmpty(cfg.Extra["reasoning_effort"], cfg.Extra["effort"])); e != "" && id != ProviderOllama {
		p.ReasoningEffort = e
	}
	if id == ProviderOpenRouter {
		p.Extra = map[string]any{"usage": map[string]bool{"include": true}}
	}
	if id == ProviderGroq {
		groqLimits(&p, req)
	}
	r, err := m.oai(id, cfg).chat(ctx, p)
	if r == nil {
		return nil, err
	}
	res := &callResult{Text: r.Text, Model: firstNonEmpty(r.Model, modelID), InTokens: r.InTokens, OutTokens: r.OutTokens}
	if r.Cost > 0 {
		res.Cost, res.CostReported = r.Cost, true
	}
	return res, err
}

// groqTPM is the free plan's tokens-per-minute limit per model. Groq counts
// the prompt plus the requested max_tokens against it, so a large max_tokens
// fails even for a short answer.
const groqTPM = 8000

// groqLimits fits a call into Groq's free plan: max_tokens leaves room for the
// prompt, and GPT-OSS thinks at low effort unless the user set an effort.
func groqLimits(p *oaiChatParams, req Request) {
	promptTokens := (utf8.RuneCountInString(req.System+req.Prompt)*2)/5 + 300*len(req.Images) // about 2.5 characters per token (Greek is denser than English)
	budget := groqTPM - promptTokens - 200
	if budget < 1024 {
		budget = 1024
	}
	if p.MaxTokens <= 0 || p.MaxTokens > budget {
		p.MaxTokens = budget
	}
	if p.ReasoningEffort == "" && strings.Contains(strings.ToLower(p.Model), "gpt-oss") {
		p.ReasoningEffort = "low"
	}
}

// ---------------------------------------------------------------------------
// Small helpers
// ---------------------------------------------------------------------------

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if strings.EqualFold(x, v) {
			return true
		}
	}
	return false
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "..."
}

// hashUser turns a user name into an opaque id for provider metadata.
func hashUser(u string) string {
	sum := sha256.Sum256([]byte("kleos:" + u))
	return hex.EncodeToString(sum[:8])
}
