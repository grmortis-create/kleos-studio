package ai

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
)

// procResult is the outcome of one CLI process run.
type procResult struct {
	Stdout   []byte
	Stderr   []byte
	ExitCode int
	Elapsed  time.Duration
}

// capBuffer is a bytes.Buffer that silently stops growing at max bytes.
type capBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
	max int
}

func (b *capBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if room := b.max - b.buf.Len(); room > 0 {
		if len(p) > room {
			b.buf.Write(p[:room])
		} else {
			b.buf.Write(p)
		}
	}
	return len(p), nil
}

func (b *capBuffer) Bytes() []byte {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]byte(nil), b.buf.Bytes()...)
}

// npmShimRe finds the JS entry point in an npm-generated .cmd shim:
//
//	"%_prog%"  "%dp0%\node_modules\@openai\codex\bin\codex.js" %*
var npmShimRe = regexp.MustCompile(`(?i)"%dp0%\\([^"]+?\.(?:js|cjs|mjs))"`)

// resolveNpmShim turns an npm .cmd shim into (node.exe, script.js) so we can
// start node directly: no cmd.exe in between means no argument re-parsing by
// cmd.exe and a clean process tree.
func resolveNpmShim(shim string) (node, script string, ok bool) {
	data, err := os.ReadFile(shim)
	if err != nil || len(data) > 64<<10 {
		return "", "", false
	}
	m := npmShimRe.FindSubmatch(data)
	if m == nil {
		return "", "", false
	}
	dir := filepath.Dir(shim)
	script = filepath.Join(dir, string(m[1]))
	if _, err := os.Stat(script); err != nil {
		return "", "", false
	}
	if local := filepath.Join(dir, "node.exe"); fileExists(local) {
		return local, script, true
	}
	if n, err := exec.LookPath("node"); err == nil {
		return n, script, true
	}
	return "", "", false
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// commandFor builds the argv for bin (resolving Windows npm shims).
func commandFor(bin string, args []string) (string, []string) {
	if runtime.GOOS == "windows" {
		low := strings.ToLower(bin)
		if strings.HasSuffix(low, ".cmd") || strings.HasSuffix(low, ".bat") {
			if node, script, ok := resolveNpmShim(bin); ok {
				return node, append([]string{script}, args...)
			}
			// Fallback: CreateProcess runs .cmd files through cmd.exe. Our
			// arguments are validated (no quotes, %, ^, &, newlines).
		}
	}
	return bin, args
}

// safeArgRe guards values we pass on a command line (model ids, paths).
var safeArgRe = regexp.MustCompile(`^[\p{L}\p{N} ._:/\\@~()+=,\[\]-]+$`)

func safeArg(s string) bool { return s != "" && len(s) < 1024 && safeArgRe.MatchString(s) }

// runProcess runs bin with args in dir, feeding stdin, with a timeout. On
// timeout or context cancellation the whole process tree is killed.
func runProcess(ctx context.Context, bin string, args []string, stdin string, dir string, timeout time.Duration) (*procResult, error) {
	if timeout <= 0 {
		timeout = 180 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	name, argv := commandFor(bin, args)
	cmd := exec.CommandContext(ctx, name, argv...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "NO_COLOR=1", "FORCE_COLOR=0")
	cmd.Stdin = strings.NewReader(stdin)
	stdout := &capBuffer{max: 16 << 20}
	stderr := &capBuffer{max: 1 << 20}
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	hideAndGroup(cmd)
	cmd.Cancel = func() error { return killTree(cmd.Process) }
	cmd.WaitDelay = 5 * time.Second

	start := time.Now()
	err := cmd.Run()
	res := &procResult{Stdout: stdout.Bytes(), Stderr: stderr.Bytes(), Elapsed: time.Since(start)}
	if cmd.ProcessState != nil {
		res.ExitCode = cmd.ProcessState.ExitCode()
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		if errors.Is(ctxErr, context.DeadlineExceeded) {
			return res, fmt.Errorf("ai: %s timed out after %s: %w", filepath.Base(bin), timeout, ctxErr)
		}
		return res, fmt.Errorf("ai: %s canceled: %w", filepath.Base(bin), ctxErr)
	}
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return res, nil // non-zero exit: callers inspect output + ExitCode
		}
		return res, fmt.Errorf("ai: start %s: %w", filepath.Base(bin), err)
	}
	return res, nil
}

// tail returns the last n bytes of b as a trimmed single string.
func tail(b []byte, n int) string {
	s := strings.TrimSpace(string(b))
	if len(s) > n {
		s = "..." + s[len(s)-n:]
	}
	return s
}

// findBinary locates a CLI: explicit override, PATH, then well-known install
// locations (servers often run with a minimal PATH).
func findBinary(name, override string) (string, error) {
	if override != "" {
		if fileExists(override) {
			return override, nil
		}
		if p, err := exec.LookPath(override); err == nil {
			return p, nil
		}
		return "", fmt.Errorf("ai: command %q not found", override)
	}
	if p, err := exec.LookPath(name); err == nil {
		return p, nil
	}
	home, _ := os.UserHomeDir()
	var cands []string
	if runtime.GOOS == "windows" {
		appData := os.Getenv("APPDATA")
		local := os.Getenv("LOCALAPPDATA")
		cands = []string{
			filepath.Join(appData, "npm", name+".cmd"),
			filepath.Join(home, ".local", "bin", name+".exe"),
			filepath.Join(home, ".claude", "local", name+".exe"),
			filepath.Join(local, "Programs", name, name+".exe"),
			filepath.Join(local, "Programs", "Ollama", name+".exe"),
			filepath.Join(home, "scoop", "shims", name+".exe"),
			filepath.Join(home, ".bun", "bin", name+".exe"),
		}
	} else {
		cands = []string{
			filepath.Join(home, ".local", "bin", name),
			filepath.Join(home, ".claude", "local", name),
			"/opt/homebrew/bin/" + name,
			"/usr/local/bin/" + name,
			"/usr/bin/" + name,
			filepath.Join(home, ".npm-global", "bin", name),
			filepath.Join(home, ".bun", "bin", name),
			filepath.Join(home, ".volta", "bin", name),
		}
	}
	for _, c := range cands {
		if fileExists(c) {
			return c, nil
		}
	}
	return "", fmt.Errorf("ai: %s not found on PATH", name)
}
