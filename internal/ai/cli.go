package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const cliTimeout = 180 * time.Second

// cliJob is everything a CLI driver needs for one call.
type cliJob struct {
	Bin    string
	Dir    string // empty temp working dir
	Model  string
	Effort string
	System string
	Prompt string
	Images []string // absolute paths of image files inside Dir
}

// completeCLI runs one prompt through claude / codex / gemini.
func (m *Manager) completeCLI(ctx context.Context, id string, cfg providerConfig, req Request, modelID string) (*callResult, error) {
	det := m.detection(id)
	bin := det.Path
	if bin == "" {
		p, err := findBinary(specs[id].Binary, cfg.Command)
		if err != nil {
			return nil, fmt.Errorf("%w: %s is not installed", ErrNotConfigured, id)
		}
		bin = p
	}
	if modelID != "" && !safeArg(modelID) {
		return nil, fmt.Errorf("ai: %s: invalid model id %q", id, modelID)
	}
	dir, err := os.MkdirTemp("", "kleos-ai-*")
	if err != nil {
		return nil, fmt.Errorf("ai: %s: temp dir: %w", id, err)
	}
	defer os.RemoveAll(dir)

	job := cliJob{Bin: bin, Dir: dir, Model: modelID, System: req.System, Prompt: req.Prompt,
		Effort: strings.ToLower(strings.TrimSpace(cfg.Extra["effort"]))}
	for i, img := range req.Images {
		ext := ".jpg"
		switch mimeOf(img) {
		case "image/png":
			ext = ".png"
		case "image/webp":
			ext = ".webp"
		case "image/gif":
			ext = ".gif"
		}
		p := filepath.Join(dir, fmt.Sprintf("image-%d%s", i+1, ext))
		if err := os.WriteFile(p, img, 0o600); err != nil {
			return nil, fmt.Errorf("ai: %s: write image: %w", id, err)
		}
		job.Images = append(job.Images, p)
	}
	timeout := m.cliTimeout
	if timeout <= 0 {
		timeout = cliTimeout
	}
	switch id {
	case ProviderClaudeCLI:
		return runClaudeCLI(ctx, job, timeout)
	case ProviderCodexCLI:
		return runCodexCLI(ctx, job, timeout)
	case ProviderGeminiCLI:
		return runGeminiCLI(ctx, job, timeout)
	}
	return nil, fmt.Errorf("ai: unknown CLI provider %q", id)
}

// joinedPrompt merges system and user prompt for CLIs without a system flag.
func joinedPrompt(system, prompt string) string {
	if strings.TrimSpace(system) == "" {
		return prompt
	}
	return "<instructions>\n" + strings.TrimSpace(system) + "\n</instructions>\n\n" + prompt
}

func imageNote(paths []string) string {
	if len(paths) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n\nATTACHED IMAGE")
	if len(paths) > 1 {
		b.WriteString("S")
	}
	b.WriteString(" (the current thumbnail) - open and look at it before answering:\n")
	for _, p := range paths {
		b.WriteString("- " + p + "\n")
	}
	return b.String()
}

// ---------------------------------------------------------------------------
// Claude Code: claude -p --output-format json (prompt on stdin)
// ---------------------------------------------------------------------------

// claudeCLIArgs builds the flags. minimal=true drops optional flags that an
// older CLI may not know.
func claudeCLIArgs(job cliJob, systemFile string, minimal bool) []string {
	args := []string{"-p", "--output-format", "json"}
	if !minimal {
		args = append(args, "--no-session-persistence", "--safe-mode")
		if validEfforts[job.Effort] {
			args = append(args, "--effort", job.Effort)
		} else {
			args = append(args, "--effort", "medium")
		}
	}
	if systemFile != "" {
		args = append(args, "--system-prompt-file", systemFile)
	}
	if len(job.Images) > 0 {
		args = append(args, "--tools", "Read", "--allowed-tools", "Read")
	} else {
		args = append(args, "--tools", "")
	}
	if job.Model != "" {
		args = append(args, "--model", job.Model)
	}
	return args
}

type claudeCLIOut struct {
	Type         string   `json:"type"`
	Subtype      string   `json:"subtype"`
	IsError      bool     `json:"is_error"`
	Result       string   `json:"result"`
	StopReason   string   `json:"stop_reason"`
	TotalCostUSD *float64 `json:"total_cost_usd"`
	Usage        struct {
		InputTokens              int `json:"input_tokens"`
		CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
		CacheReadInputTokens     int `json:"cache_read_input_tokens"`
		OutputTokens             int `json:"output_tokens"`
	} `json:"usage"`
	ModelUsage map[string]struct {
		InputTokens              int     `json:"inputTokens"`
		OutputTokens             int     `json:"outputTokens"`
		CacheReadInputTokens     int     `json:"cacheReadInputTokens"`
		CacheCreationInputTokens int     `json:"cacheCreationInputTokens"`
		CostUSD                  float64 `json:"costUSD"`
	} `json:"modelUsage"`
	APIErrorStatus any `json:"api_error_status"`
}

func runClaudeCLI(ctx context.Context, job cliJob, timeout time.Duration) (*callResult, error) {
	systemFile := ""
	if strings.TrimSpace(job.System) != "" {
		systemFile = filepath.Join(job.Dir, "system-prompt.md")
		if err := os.WriteFile(systemFile, []byte(job.System), 0o600); err != nil {
			return nil, fmt.Errorf("ai: claude-cli: write system prompt: %w", err)
		}
	}
	stdin := job.Prompt + imageNote(job.Images)
	if len(job.Images) > 0 {
		stdin += "Use the Read tool on the image path above, then answer.\n"
	}
	pr, err := runProcess(ctx, job.Bin, claudeCLIArgs(job, systemFile, false), stdin, job.Dir, timeout)
	if err != nil {
		return nil, err
	}
	if pr.ExitCode != 0 && strings.Contains(strings.ToLower(string(pr.Stderr)), "unknown option") {
		// Older CLI: retry with the minimal flag set.
		pr, err = runProcess(ctx, job.Bin, claudeCLIArgs(job, systemFile, true), stdin, job.Dir, timeout)
		if err != nil {
			return nil, err
		}
	}
	return parseClaudeCLI(pr.Stdout, pr.Stderr, pr.ExitCode)
}

// parseClaudeCLI parses `claude -p --output-format json` output.
func parseClaudeCLI(stdout, stderr []byte, exitCode int) (*callResult, error) {
	var out claudeCLIOut
	raw := bytes.TrimSpace(stdout)
	if err := json.Unmarshal(raw, &out); err != nil {
		js, jerr := ExtractJSON(string(raw))
		if jerr != nil || json.Unmarshal([]byte(js), &out) != nil {
			msg := tail(stderr, 400)
			if msg == "" {
				msg = tail(stdout, 400)
			}
			return nil, fmt.Errorf("ai: claude-cli: exit %d: %s", exitCode, msg)
		}
	}
	res := &callResult{Text: out.Result}
	best := -1
	for name, u := range out.ModelUsage {
		res.InTokens += u.InputTokens + u.CacheReadInputTokens + u.CacheCreationInputTokens
		res.OutTokens += u.OutputTokens
		if u.OutputTokens > best || (u.OutputTokens == best && name < res.Model) {
			best, res.Model = u.OutputTokens, name
		}
	}
	if len(out.ModelUsage) == 0 {
		res.InTokens = out.Usage.InputTokens + out.Usage.CacheReadInputTokens + out.Usage.CacheCreationInputTokens
		res.OutTokens = out.Usage.OutputTokens
	}
	if out.TotalCostUSD != nil {
		res.Cost, res.CostReported = *out.TotalCostUSD, true
	}
	if out.StopReason == "refusal" {
		return res, fmt.Errorf("%w: %s", ErrRefused, firstLine(out.Result))
	}
	if out.IsError || (exitCode != 0 && strings.TrimSpace(out.Result) == "") {
		msg := strings.TrimSpace(out.Result)
		if msg == "" {
			msg = tail(stderr, 400)
		}
		if msg == "" {
			msg = out.Subtype
		}
		return res, fmt.Errorf("ai: claude-cli: %s", msg)
	}
	if strings.TrimSpace(out.Result) == "" {
		return res, errors.New("ai: claude-cli: empty answer")
	}
	return res, nil
}

// ---------------------------------------------------------------------------
// Codex: codex exec --json -o <file> (prompt on stdin)
// ---------------------------------------------------------------------------

func codexArgs(job cliJob, lastFile string) []string {
	args := []string{"exec", "--skip-git-repo-check", "--sandbox", "read-only", "--ephemeral",
		"--color", "never", "--json", "-o", lastFile}
	if job.Model != "" {
		args = append(args, "-m", job.Model)
	}
	effort := job.Effort
	if !validEfforts[effort] {
		effort = "medium"
	}
	args = append(args, "-c", "model_reasoning_effort="+effort)
	// -i takes one or more files, so it goes last; the prompt comes from
	// stdin because no positional prompt is given.
	for _, img := range job.Images {
		args = append(args, "-i", img)
	}
	return args
}

func runCodexCLI(ctx context.Context, job cliJob, timeout time.Duration) (*callResult, error) {
	lastFile := filepath.Join(job.Dir, "last-message.txt")
	stdin := joinedPrompt(job.System, job.Prompt)
	if len(job.Images) > 0 {
		stdin += "\n\nThe current thumbnail is attached as an image."
	}
	stdin += "\n\nAnswer directly in your final message. Do not run commands, do not create or edit files."
	pr, err := runProcess(ctx, job.Bin, codexArgs(job, lastFile), stdin, job.Dir, timeout)
	if err != nil {
		return nil, err
	}
	last, _ := os.ReadFile(lastFile)
	return parseCodexEvents(pr.Stdout, pr.Stderr, last, pr.ExitCode, job.Model)
}

// parseCodexEvents reads the JSONL event stream of `codex exec --json`.
func parseCodexEvents(stdout, stderr, lastMessage []byte, exitCode int, modelID string) (*callResult, error) {
	res := &callResult{Model: modelID}
	var agentText, failMsg, lastErr string
	sc := bufio.NewScanner(bytes.NewReader(stdout))
	sc.Buffer(make([]byte, 0, 64<<10), 16<<20)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 || line[0] != '{' {
			continue
		}
		var ev struct {
			Type    string `json:"type"`
			Message string `json:"message"`
			Item    *struct {
				Type    string `json:"type"`
				Text    string `json:"text"`
				Message string `json:"message"`
			} `json:"item"`
			Usage *struct {
				InputTokens       int `json:"input_tokens"`
				CachedInputTokens int `json:"cached_input_tokens"`
				OutputTokens      int `json:"output_tokens"`
			} `json:"usage"`
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(line, &ev) != nil {
			continue
		}
		switch ev.Type {
		case "item.completed":
			if ev.Item != nil && ev.Item.Type == "agent_message" && ev.Item.Text != "" {
				agentText = ev.Item.Text
			}
		case "turn.completed":
			if ev.Usage != nil {
				res.InTokens += ev.Usage.InputTokens
				res.OutTokens += ev.Usage.OutputTokens
			}
		case "turn.failed":
			if ev.Error != nil {
				failMsg = ev.Error.Message
			}
		case "error":
			lastErr = ev.Message
		}
	}
	res.Text = strings.TrimSpace(string(lastMessage))
	if res.Text == "" {
		res.Text = agentText
	}
	if failMsg != "" {
		return res, fmt.Errorf("ai: codex-cli: %s", codexHint(failMsg))
	}
	if res.Text == "" {
		msg := lastErr
		if msg == "" {
			msg = tail(stderr, 400)
		}
		if msg == "" {
			msg = fmt.Sprintf("exit %d, no answer", exitCode)
		}
		return res, fmt.Errorf("ai: codex-cli: %s", codexHint(msg))
	}
	return res, nil
}

func codexHint(msg string) string {
	if strings.Contains(msg, "401") || strings.Contains(strings.ToLower(msg), "unauthorized") {
		return "not signed in - run `codex login` in a terminal (" + firstLine(msg) + ")"
	}
	return msg
}

// ---------------------------------------------------------------------------
// Gemini CLI: gemini -p <instruction> -o json (prompt on stdin)
// ---------------------------------------------------------------------------

func geminiArgs(job cliJob) []string {
	p := "Follow the instructions above and reply exactly in the requested format."
	if len(job.Images) > 0 {
		refs := make([]string, 0, len(job.Images))
		for _, img := range job.Images {
			refs = append(refs, "@"+filepath.Base(img)) // relative to the working dir
		}
		p = strings.Join(refs, " ") + " (the current thumbnail). " + p
	}
	args := []string{"-p", p, "-o", "json", "--skip-trust"}
	if job.Model != "" {
		args = append(args, "-m", job.Model)
	}
	return args
}

func runGeminiCLI(ctx context.Context, job cliJob, timeout time.Duration) (*callResult, error) {
	stdin := joinedPrompt(job.System, job.Prompt)
	pr, err := runProcess(ctx, job.Bin, geminiArgs(job), stdin, job.Dir, timeout)
	if err != nil {
		return nil, err
	}
	return parseGeminiCLI(pr.Stdout, pr.Stderr, pr.ExitCode)
}

type geminiCLIOut struct {
	Response *string `json:"response"`
	Stats    *struct {
		Models map[string]struct {
			Tokens struct {
				Input      int `json:"input"`
				Prompt     int `json:"prompt"`
				Candidates int `json:"candidates"`
				Thoughts   int `json:"thoughts"`
				Cached     int `json:"cached"`
			} `json:"tokens"`
		} `json:"models"`
	} `json:"stats"`
	Error *struct {
		Type    string `json:"type"`
		Message string `json:"message"`
		Code    any    `json:"code"`
	} `json:"error"`
}

// parseGeminiCLI parses `gemini -o json` output (there may be log lines
// around the JSON document).
func parseGeminiCLI(stdout, stderr []byte, exitCode int) (*callResult, error) {
	var out geminiCLIOut
	decoded := false
	// The JSON document is on stdout; errors are written to stderr.
	for _, stream := range [][]byte{stdout, stderr} {
		raw := bytes.TrimSpace(stream)
		if len(raw) == 0 {
			continue
		}
		if json.Unmarshal(raw, &out) == nil {
			decoded = true
			break
		}
		if js, err := ExtractJSON(string(raw)); err == nil && json.Unmarshal([]byte(js), &out) == nil {
			decoded = true
			break
		}
	}
	if !decoded {
		msg := tail(stderr, 400)
		if msg == "" {
			msg = tail(stdout, 400)
		}
		return nil, fmt.Errorf("ai: gemini-cli: exit %d: %s", exitCode, msg)
	}
	res := &callResult{}
	if out.Stats != nil {
		names := make([]string, 0, len(out.Stats.Models))
		for n := range out.Stats.Models {
			names = append(names, n)
		}
		sort.Strings(names)
		best := -1
		for _, n := range names {
			t := out.Stats.Models[n].Tokens
			in := t.Prompt
			if in == 0 {
				in = t.Input
			}
			res.InTokens += in
			res.OutTokens += t.Candidates + t.Thoughts
			if t.Candidates > best {
				best, res.Model = t.Candidates, n
			}
		}
	}
	if out.Error != nil && out.Error.Message != "" {
		msg := out.Error.Message
		if strings.Contains(msg, "Auth method") || strings.Contains(strings.ToLower(msg), "login") {
			msg = "not signed in - run `gemini` once in a terminal to sign in (" + firstLine(msg) + ")"
		}
		return res, fmt.Errorf("ai: gemini-cli: %s", msg)
	}
	if out.Response == nil || strings.TrimSpace(*out.Response) == "" {
		msg := tail(stderr, 400)
		if msg == "" {
			msg = fmt.Sprintf("exit %d, no answer", exitCode)
		}
		return res, fmt.Errorf("ai: gemini-cli: %s", msg)
	}
	res.Text = *out.Response
	return res, nil
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = s[:i]
	}
	if len(s) > 240 {
		s = s[:240] + "..."
	}
	return s
}

// ---------------------------------------------------------------------------
// Detection
// ---------------------------------------------------------------------------

// detection is the live state of a CLI or local server.
type detection struct {
	Installed bool
	Path      string
	Version   string
	LoggedIn  *bool // nil = unknown
	Note      string
	Reachable bool     // ollama server answers
	Models    []string // ollama: pulled models
	At        time.Time
}

var versionRe = regexp.MustCompile(`\d+\.\d+(?:\.\d+)?(?:[-+][0-9A-Za-z.]+)?`)

// detectCLI finds a CLI, reads its version and (cheaply) its sign-in state.
func detectCLI(ctx context.Context, id, override string) detection {
	d := detection{At: time.Now()}
	s := specs[id]
	p, err := findBinary(s.Binary, override)
	if err != nil {
		d.Note = err.Error()
		return d
	}
	d.Installed, d.Path = true, p
	dir := os.TempDir()
	if pr, err := runProcess(ctx, p, []string{"--version"}, "", dir, 25*time.Second); err == nil {
		out := string(pr.Stdout) + " " + string(pr.Stderr)
		if v := versionRe.FindString(out); v != "" {
			d.Version = v
		}
	} else {
		d.Note = err.Error()
	}
	d.LoggedIn = loginState(ctx, id, p)
	return d
}

// loginState returns whether the CLI is signed in (nil when unknown).
func loginState(ctx context.Context, id, bin string) *bool {
	yes, no := true, false
	dir := os.TempDir()
	switch id {
	case ProviderClaudeCLI:
		pr, err := runProcess(ctx, bin, []string{"auth", "status"}, "", dir, 20*time.Second)
		if err != nil {
			return nil
		}
		var st struct {
			LoggedIn *bool `json:"loggedIn"`
		}
		if js, err := ExtractJSON(string(pr.Stdout)); err == nil && json.Unmarshal([]byte(js), &st) == nil && st.LoggedIn != nil {
			return st.LoggedIn
		}
	case ProviderCodexCLI:
		pr, err := runProcess(ctx, bin, []string{"login", "status"}, "", dir, 20*time.Second)
		if err != nil {
			return nil
		}
		out := strings.ToLower(string(pr.Stdout) + string(pr.Stderr))
		switch {
		case strings.Contains(out, "not logged in"):
			return &no
		case strings.Contains(out, "logged in"):
			return &yes
		}
	case ProviderGeminiCLI:
		home, _ := os.UserHomeDir()
		gdir := filepath.Join(home, ".gemini")
		if fileExists(filepath.Join(gdir, "oauth_creds.json")) || fileExists(filepath.Join(gdir, "google_accounts.json")) {
			return &yes
		}
		for _, k := range []string{"GEMINI_API_KEY", "GOOGLE_API_KEY", "GOOGLE_GENAI_USE_VERTEXAI", "GOOGLE_GENAI_USE_GCA"} {
			if os.Getenv(k) != "" {
				return &yes
			}
		}
		if b, err := os.ReadFile(filepath.Join(gdir, "settings.json")); err == nil && bytes.Contains(b, []byte("selectedType")) {
			return &yes
		}
		return &no
	}
	return nil
}

func loginHint(id string) string {
	switch id {
	case ProviderClaudeCLI:
		return "Claude Code is not signed in, or its login expired: open a terminal, run `claude auth login`, then try again."
	case ProviderCodexCLI:
		return "Not signed in: run `codex login` in a terminal."
	case ProviderGeminiCLI:
		return "Not signed in: run `gemini` in a terminal and choose a sign-in method."
	}
	return "Not signed in."
}
