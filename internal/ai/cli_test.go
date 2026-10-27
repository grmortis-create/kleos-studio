package ai

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Captured from `claude -p --output-format json` (v2.1.302), trimmed.
const claudeCLISample = `{"type":"result","subtype":"success","is_error":false,"duration_ms":2438,"result":"OK","stop_reason":"end_turn","session_id":"7ba8","total_cost_usd":0.0001214,"usage":{"input_tokens":2,"cache_creation_input_tokens":596,"cache_read_input_tokens":0,"output_tokens":4},"modelUsage":{"claude-haiku-5-5":{"inputTokens":2,"outputTokens":4,"cacheReadInputTokens":0,"cacheCreationInputTokens":596,"costUSD":0.0001214}},"permission_denials":[]}`

func TestParseClaudeCLI(t *testing.T) {
	res, err := parseClaudeCLI([]byte(claudeCLISample), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "OK" || res.Model != "claude-haiku-5-5" || res.InTokens != 598 || res.OutTokens != 4 || !res.CostReported || res.Cost != 0.0001214 {
		t.Fatalf("res = %+v", res)
	}
	tests := []struct {
		name   string
		stdout string
		stderr string
		code   int
		want   string
	}{
		{"is_error", `{"type":"result","subtype":"success","is_error":true,"result":"Invalid API key · Please run /login"}`, "", 1, "Please run /login"},
		{"refusal", `{"type":"result","is_error":false,"result":"","stop_reason":"refusal"}`, "", 0, "declined"},
		{"not json", "error: unknown option '--frobnicate'", "error: unknown option", 1, "unknown option"},
		{"empty", `{"type":"result","is_error":false,"result":""}`, "", 0, "empty answer"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseClaudeCLI([]byte(tc.stdout), []byte(tc.stderr), tc.code)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestParseCodexEvents(t *testing.T) {
	ok := `{"type":"thread.started","thread_id":"t1"}
{"type":"turn.started"}
{"type":"item.completed","item":{"id":"item_0","type":"reasoning","text":"thinking"}}
{"type":"item.completed","item":{"id":"item_1","type":"agent_message","text":"OK"}}
{"type":"turn.completed","usage":{"input_tokens":2400,"cached_input_tokens":0,"output_tokens":12}}`
	res, err := parseCodexEvents([]byte(ok), nil, nil, 0, "gpt-6.1-sol")
	if err != nil || res.Text != "OK" || res.InTokens != 2400 || res.OutTokens != 12 || res.Model != "gpt-6.1-sol" {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	// The -o file wins over the event stream.
	res, _ = parseCodexEvents([]byte(ok), nil, []byte("from file\n"), 0, "")
	if res.Text != "from file" {
		t.Fatalf("text = %q", res.Text)
	}
	// Captured from codex 0.145 without a login.
	fail := `{"type":"thread.started","thread_id":"t2"}
{"type":"turn.started"}
{"type":"error","message":"Reconnecting... 2/5 (unexpected status 401 Unauthorized: Missing bearer or basic authentication in header)"}
{"type":"turn.failed","error":{"message":"unexpected status 401 Unauthorized: Missing bearer or basic authentication in header, url: https://api.openai.com/v1/responses"}}`
	_, err = parseCodexEvents([]byte(fail), nil, nil, 1, "")
	if err == nil || !strings.Contains(err.Error(), "codex login") {
		t.Fatalf("err = %v", err)
	}
}

func TestParseGeminiCLI(t *testing.T) {
	ok := "Loaded cached credentials.\n" + `{
  "session_id": "s1",
  "response": "OK",
  "stats": {"models": {
    "gemini-3.5-flash-lite": {"api": {"totalRequests": 1}, "tokens": {"input": 0, "prompt": 900, "candidates": 3, "total": 903, "cached": 0, "thoughts": 0, "tool": 0}},
    "gemini-3.1-pro-preview": {"api": {"totalRequests": 1}, "tokens": {"input": 0, "prompt": 5200, "candidates": 40, "total": 5300, "cached": 0, "thoughts": 60, "tool": 0}}
  }}
}`
	res, err := parseGeminiCLI([]byte(ok), nil, 0)
	if err != nil || res.Text != "OK" || res.Model != "gemini-3.1-pro-preview" || res.InTokens != 6100 || res.OutTokens != 103 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	// Captured from gemini 0.57 without auth.
	authErr := `{"session_id":"s2","error":{"type":"Error","message":"Please set an Auth method in your C:\\Users\\x\\.gemini\\settings.json or specify one of the following environment variables before running: GEMINI_API_KEY, GOOGLE_GENAI_USE_VERTEXAI, GOOGLE_GENAI_USE_GCA","code":41}}`
	_, err = parseGeminiCLI([]byte(authErr), nil, 41)
	if err == nil || !strings.Contains(err.Error(), "not signed in") {
		t.Fatalf("err = %v", err)
	}
	// gemini 0.57 writes the error document to stderr.
	_, err = parseGeminiCLI(nil, []byte(authErr), 41)
	if err == nil || !strings.Contains(err.Error(), "not signed in") {
		t.Fatalf("stderr err = %v", err)
	}
}

func TestCLIArgs(t *testing.T) {
	job := cliJob{Model: "claude-sonnet-5-5", Effort: "high", Dir: "D"}
	got := strings.Join(claudeCLIArgs(job, "D/system-prompt.md", false), " ")
	for _, want := range []string{"-p --output-format json", "--no-session-persistence", "--safe-mode", "--effort high",
		"--system-prompt-file D/system-prompt.md", "--tools ", "--model claude-sonnet-5-5"} {
		if !strings.Contains(got, want) {
			t.Errorf("claude args %q missing %q", got, want)
		}
	}
	job.Images = []string{"D/image-1.jpg"}
	got = strings.Join(claudeCLIArgs(job, "", true), " ")
	if !strings.Contains(got, "--tools Read --allowed-tools Read") || strings.Contains(got, "--safe-mode") {
		t.Errorf("claude vision/minimal args = %q", got)
	}

	cargs := codexArgs(cliJob{Model: "gpt-6.1-sol", Images: []string{"D/image-1.png"}}, "D/last.txt")
	got = strings.Join(cargs, " ")
	for _, want := range []string{"exec --skip-git-repo-check --sandbox read-only --ephemeral", "--json -o D/last.txt", "-m gpt-6.1-sol", "-c model_reasoning_effort=medium"} {
		if !strings.Contains(got, want) {
			t.Errorf("codex args %q missing %q", got, want)
		}
	}
	if cargs[len(cargs)-2] != "-i" {
		t.Errorf("-i must come last (it takes several values): %q", got)
	}

	gargs := geminiArgs(cliJob{Model: "gemini-3.5-flash", Images: []string{filepath.Join("D", "image-1.jpg")}})
	got = strings.Join(gargs, " ")
	if !strings.Contains(got, "@image-1.jpg") || !strings.Contains(got, "-o json") || !strings.Contains(got, "-m gemini-3.5-flash") {
		t.Errorf("gemini args = %q", got)
	}
}

func TestSafeArg(t *testing.T) {
	for _, ok := range []string{"claude-opus-5-5", "claude-opus-5-5[1m]", "gpt-6.1-sol", "anthropic/claude-opus-5.5", `C:\Program Files\x\codex.cmd`, "llama3.2:latest"} {
		if !safeArg(ok) {
			t.Errorf("safeArg(%q) = false", ok)
		}
	}
	for _, bad := range []string{"", "a&b", "x|y", `a"b`, "%PATH%", "a^b", "a\nb", "a;b"} {
		if safeArg(bad) {
			t.Errorf("safeArg(%q) = true", bad)
		}
	}
}

func TestResolveNpmShim(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("npm .cmd shims (and node.exe) exist only on Windows")
	}
	dir := t.TempDir()
	script := filepath.Join(dir, "node_modules", "@openai", "codex", "bin", "codex.js")
	if err := os.MkdirAll(filepath.Dir(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(script, []byte("// js"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "node.exe"), []byte("MZ"), 0o755); err != nil {
		t.Fatal(err)
	}
	shim := filepath.Join(dir, "codex.cmd")
	body := "@ECHO off\r\nGOTO start\r\n:start\r\nSETLOCAL\r\nendLocal & goto #_undefined_# 2>NUL || title %COMSPEC% & \"%_prog%\"  \"%dp0%\\node_modules\\@openai\\codex\\bin\\codex.js\" %*\r\n"
	if err := os.WriteFile(shim, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	node, js, ok := resolveNpmShim(shim)
	if !ok || node != filepath.Join(dir, "node.exe") || js != script {
		t.Fatalf("node=%q js=%q ok=%v", node, js, ok)
	}
	if _, _, ok := resolveNpmShim(filepath.Join(dir, "missing.cmd")); ok {
		t.Fatal("missing shim must fail")
	}
}

// TestHelperProcess is not a real test: runProcess tests start the test
// binary itself as a child that behaves as instructed by the environment.
func TestHelperProcess(t *testing.T) {
	switch os.Getenv("KLEOS_HELPER") {
	case "":
		return
	case "echo":
		b := make([]byte, 1024)
		n, _ := os.Stdin.Read(b)
		fmt.Print("got:" + string(b[:n]))
		os.Exit(0)
	case "sleep":
		time.Sleep(60 * time.Second)
		os.Exit(0)
	case "fail":
		fmt.Fprint(os.Stderr, "boom")
		os.Exit(3)
	}
}

func helperRun(t *testing.T, mode string, timeout time.Duration) (*procResult, error) {
	t.Helper()
	t.Setenv("KLEOS_HELPER", mode)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return runProcess(context.Background(), exe, []string{"-test.run=^TestHelperProcess$"}, "hello", t.TempDir(), timeout)
}

func TestRunProcess(t *testing.T) {
	pr, err := helperRun(t, "echo", 30*time.Second)
	if err != nil || !strings.HasPrefix(string(pr.Stdout), "got:hello") || pr.ExitCode != 0 {
		t.Fatalf("echo: pr=%+v err=%v", pr, err)
	}
	pr, err = helperRun(t, "fail", 30*time.Second)
	if err != nil || pr.ExitCode != 3 || string(pr.Stderr) != "boom" {
		t.Fatalf("fail: pr=%+v err=%v", pr, err)
	}
	start := time.Now()
	_, err = helperRun(t, "sleep", 700*time.Millisecond)
	if err == nil || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("sleep: err = %v", err)
	}
	if el := time.Since(start); el > 15*time.Second {
		t.Fatalf("process tree not killed in time: %s", el)
	}
}

func TestRunProcessKillsTree(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("tree kill via process group is covered by TestRunProcess on Unix")
	}
	// cmd.exe starts a grandchild (ping); both must die at the timeout.
	cmdExe, err := exec.LookPath("cmd.exe")
	if err != nil {
		t.Skip("cmd.exe not found")
	}
	start := time.Now()
	_, err = runProcess(context.Background(), cmdExe, []string{"/d", "/c", "ping -n 30 127.0.0.1 >NUL"}, "", t.TempDir(), 800*time.Millisecond)
	if err == nil {
		t.Fatal("want timeout error")
	}
	if el := time.Since(start); el > 10*time.Second {
		t.Fatalf("tree kill took %s", el)
	}
}
