package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// Thumbnail images through the built-in image tool of the OpenAI Codex CLI:
// `codex exec` with the image_generation feature uses the ChatGPT plan of the
// signed-in user (no API key, no cost per image). Codex keeps the files under
// $CODEX_HOME/generated_images/<session>/ and is asked to copy the image into
// the working folder of the run as well.

const codexImageTimeout = 6 * time.Minute

// codexImageMu runs one image job at a time: Codex shares one plan limit,
// and the "newest file since the start" fallback stays unambiguous.
var codexImageMu sync.Mutex

// CodexState is the detected Codex CLI, for the image provider.
type CodexState struct {
	Installed bool
	Detecting bool
	Version   string
	LoggedIn  *bool // nil = unknown
	Note      string
}

// CodexImageState returns the detected Codex CLI (no process is started).
func (m *Manager) CodexImageState() CodexState {
	d := m.detection(ProviderCodexCLI)
	return CodexState{Installed: d.Installed, Detecting: d.At.IsZero(), Version: d.Version, LoggedIn: d.LoggedIn, Note: d.Note}
}

// CodexImages makes count images with the Codex CLI, one run per image.
// reference is an optional image that Codex follows or edits. Images that
// worked are returned with a nil error; the error is set only when no image
// was made.
func (m *Manager) CodexImages(ctx context.Context, prompt string, reference []byte, count int, progress func(done, total int)) ([][]byte, error) {
	cfg := m.config(ProviderCodexCLI)
	det := m.detection(ProviderCodexCLI)
	bin := det.Path
	if bin == "" {
		p, err := findBinary(specs[ProviderCodexCLI].Binary, cfg.Command)
		if err != nil {
			return nil, fmt.Errorf("%w: the Codex CLI is not installed - run `npm i -g @openai/codex`, then `codex login`", ErrNotConfigured)
		}
		bin = p
	}
	if det.LoggedIn != nil && !*det.LoggedIn {
		return nil, fmt.Errorf("%w: %s", ErrNotConfigured, loginHint(ProviderCodexCLI))
	}
	modelID := strings.TrimSpace(cfg.DefaultModel)
	if modelID != "" && !safeArg(modelID) {
		modelID = ""
	}
	if count <= 0 {
		count = 1
	}
	codexImageMu.Lock()
	defer codexImageMu.Unlock()

	var (
		out      [][]byte
		firstErr error
	)
	for i := 0; i < count; i++ {
		if err := ctx.Err(); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			break
		}
		img, err := runCodexImage(ctx, bin, modelID, prompt, reference)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			// A sign-in or install problem fails every run the same way.
			if errors.Is(err, ErrNotConfigured) {
				break
			}
		} else {
			out = append(out, img)
		}
		if progress != nil {
			progress(i+1, count)
		}
	}
	if len(out) == 0 {
		if firstErr == nil {
			firstErr = errors.New("ai: codex image: no image")
		}
		return nil, firstErr
	}
	return out, nil
}

// codexImageCommand lets tests start a fake Codex.
var codexImageCommand = func(bin string, args []string) (string, []string) { return bin, args }

// codexImageArgs builds the flags: a writable working folder (to receive the
// copy), the image tool on, low reasoning effort (the tool does the work).
func codexImageArgs(dir, lastFile, modelID, refPath string) []string {
	args := []string{"exec", "--skip-git-repo-check", "--sandbox", "workspace-write", "--color", "never", "--json",
		"-o", lastFile, "-C", dir, "--enable", "image_generation", "-c", "model_reasoning_effort=low"}
	if modelID != "" {
		args = append(args, "-m", modelID)
	}
	// -i takes one or more files, so it goes last; the prompt is on stdin.
	if refPath != "" {
		args = append(args, "-i", refPath)
	}
	return args
}

func codexImagePrompt(brief string, hasRef bool) string {
	var b strings.Builder
	if hasRef {
		b.WriteString("Edit the attached image with your built-in image generation tool, exactly as the brief says.\n\n")
	} else {
		b.WriteString("Create one YouTube thumbnail image with your built-in image generation tool.\n\n")
	}
	b.WriteString("<brief>\n" + strings.TrimSpace(brief) + "\n</brief>\n\n")
	b.WriteString("Rules:\n")
	b.WriteString("- Use the image generation tool. Do not write code, do not draw the image with Python or another program, and do not call a web API.\n")
	b.WriteString("- Landscape 16:9 (for example 1536x864). Make exactly one image.\n")
	if hasRef {
		b.WriteString("- The attached image is the reference (the current thumbnail or a photo). Follow the brief about what to keep from it.\n")
	}
	b.WriteString("- When the image is ready, save a copy in the current working folder as thumbnail.png. Copy the generated file with a shell command if necessary.\n")
	b.WriteString("- Then reply with one line: SAVED: <absolute path of the saved file>\n")
	return b.String()
}

func runCodexImage(ctx context.Context, bin, modelID, prompt string, reference []byte) ([]byte, error) {
	dir, err := os.MkdirTemp("", "kleos-codex-image-*")
	if err != nil {
		return nil, fmt.Errorf("ai: codex image: temp dir: %w", err)
	}
	defer os.RemoveAll(dir)
	refPath := ""
	if len(reference) > 0 {
		ext := ".jpg"
		switch mimeOf(reference) {
		case "image/png":
			ext = ".png"
		case "image/webp":
			ext = ".webp"
		}
		refPath = filepath.Join(dir, "reference"+ext)
		if err := os.WriteFile(refPath, reference, 0o600); err != nil {
			return nil, fmt.Errorf("ai: codex image: write reference: %w", err)
		}
	}
	lastFile := filepath.Join(dir, "last-message.txt")
	start := time.Now()
	name, args := codexImageCommand(bin, codexImageArgs(dir, lastFile, modelID, refPath))
	pr, err := runProcess(ctx, name, args, codexImagePrompt(prompt, refPath != ""), dir, codexImageTimeout)
	if err != nil {
		return nil, fmt.Errorf("ai: codex image: %w", err)
	}
	run := scanCodexImageEvents(pr.Stdout)
	if last, err := os.ReadFile(lastFile); err == nil && len(bytes.TrimSpace(last)) > 0 {
		run.text = string(last)
	}
	run.paths = append(run.paths, savedPaths(run.text)...)
	if img := pickCodexImage(dir, refPath, run, codexHome(), start); img != nil {
		return img, nil
	}
	switch {
	case run.fail != "":
		return nil, codexImageErr(run.fail)
	case run.lastErr != "":
		return nil, codexImageErr(run.lastErr)
	}
	msg := "Codex finished without an image"
	if t := firstLine(run.text); t != "" {
		msg += " (" + t + ")"
	} else if t := tail(pr.Stderr, 300); t != "" {
		msg += " (" + t + ")"
	}
	return nil, fmt.Errorf("ai: codex image: %s. Image generation in Codex needs a ChatGPT plan and a recent Codex CLI - run `codex update`", msg)
}

func codexImageErr(msg string) error {
	h := codexHint(msg)
	if strings.HasPrefix(h, "not signed in") {
		return fmt.Errorf("%w: codex image: %s", ErrNotConfigured, h)
	}
	return fmt.Errorf("ai: codex image: %s", h)
}

// codexImageRun is what the JSONL event stream of one run tells us.
type codexImageRun struct {
	threadID string
	paths    []string // image file paths found in the events
	inline   [][]byte // base64 images found in the events
	text     string   // last agent message
	fail     string   // turn.failed message
	lastErr  string   // last "error" event
}

var imageExtRe = regexp.MustCompile(`(?i)\.(png|jpe?g|webp)$`)

func scanCodexImageEvents(stdout []byte) codexImageRun {
	var run codexImageRun
	sc := bufio.NewScanner(bytes.NewReader(stdout))
	sc.Buffer(make([]byte, 0, 64<<10), 64<<20)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 || line[0] != '{' {
			continue
		}
		var ev map[string]any
		if json.Unmarshal(line, &ev) != nil {
			continue
		}
		typ, _ := ev["type"].(string)
		switch typ {
		case "thread.started":
			run.threadID, _ = ev["thread_id"].(string)
		case "turn.failed":
			if e, ok := ev["error"].(map[string]any); ok {
				run.fail, _ = e["message"].(string)
			}
		case "error":
			run.lastErr, _ = ev["message"].(string)
		case "item.completed":
			if it, ok := ev["item"].(map[string]any); ok {
				if t, _ := it["type"].(string); t == "agent_message" {
					if s, _ := it["text"].(string); s != "" {
						run.text = s
					}
				}
			}
		}
		walkStrings(ev, func(s string) {
			switch {
			case len(s) < 1024 && imageExtRe.MatchString(strings.TrimSpace(s)):
				run.paths = append(run.paths, strings.TrimSpace(s))
			case len(s) > 2048:
				if img := decodeInlineImage(s); img != nil {
					run.inline = append(run.inline, img)
				}
			}
		})
	}
	return run
}

func walkStrings(v any, fn func(string)) {
	switch t := v.(type) {
	case string:
		fn(t)
	case map[string]any:
		for _, x := range t {
			walkStrings(x, fn)
		}
	case []any:
		for _, x := range t {
			walkStrings(x, fn)
		}
	}
}

// decodeInlineImage decodes a (data URL or plain) base64 image, or nil.
func decodeInlineImage(s string) []byte {
	if i := strings.Index(s, ","); strings.HasPrefix(s, "data:image/") && i > 0 {
		s = s[i+1:]
	}
	b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(s))
	if err != nil || !isImageData(b) {
		return nil
	}
	return b
}

func isImageData(b []byte) bool {
	switch {
	case len(b) < 12:
		return false
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")), bytes.HasPrefix(b, []byte{0xFF, 0xD8, 0xFF}):
		return true
	case bytes.HasPrefix(b, []byte("RIFF")) && string(b[8:12]) == "WEBP":
		return true
	}
	return false
}

var savedRe = regexp.MustCompile(`(?im)^\s*SAVED:\s*(.+?)\s*$`)

func savedPaths(text string) []string {
	var out []string
	for _, m := range savedRe.FindAllStringSubmatch(text, -1) {
		p := strings.Trim(m[1], "`\"' ")
		if imageExtRe.MatchString(p) {
			out = append(out, p)
		}
	}
	return out
}

func codexHome() string {
	if h := strings.TrimSpace(os.Getenv("CODEX_HOME")); h != "" {
		return h
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".codex")
}

// pickCodexImage finds the image of the run, in this order: the working
// folder, paths named in the events, base64 in the events, the session folder
// under generated_images, the newest generated image since the start.
func pickCodexImage(dir, refPath string, run codexImageRun, home string, start time.Time) []byte {
	since := start.Add(-2 * time.Second)
	if img := newestImage(dir, refPath, time.Time{}, 1); img != nil {
		return img
	}
	for i := len(run.paths) - 1; i >= 0; i-- {
		p := run.paths[i]
		if !filepath.IsAbs(p) {
			p = filepath.Join(dir, p)
		}
		if img := readImageFile(p, since); img != nil {
			return img
		}
	}
	if n := len(run.inline); n > 0 {
		return run.inline[n-1]
	}
	if home == "" {
		return nil
	}
	gen := filepath.Join(home, "generated_images")
	if run.threadID != "" && safeArg(run.threadID) {
		if img := newestImage(filepath.Join(gen, run.threadID), "", time.Time{}, 1); img != nil {
			return img
		}
	}
	return newestImage(gen, "", since, 3)
}

// newestImage returns the newest image file under root (at most depth levels
// down) modified after since, skipping skip.
func newestImage(root, skip string, since time.Time, depth int) []byte {
	type cand struct {
		path string
		mod  time.Time
	}
	var list []cand
	base := strings.Count(filepath.Clean(root), string(filepath.Separator))
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if strings.Count(filepath.Clean(p), string(filepath.Separator))-base >= depth {
				return filepath.SkipDir
			}
			return nil
		}
		if p == skip || !imageExtRe.MatchString(p) {
			return nil
		}
		if info, err := d.Info(); err == nil && info.ModTime().After(since) {
			list = append(list, cand{p, info.ModTime()})
		}
		return nil
	})
	sort.Slice(list, func(i, j int) bool { return list[i].mod.After(list[j].mod) })
	for _, c := range list {
		if img := readImageFile(c.path, since); img != nil {
			return img
		}
	}
	return nil
}

func readImageFile(p string, since time.Time) []byte {
	info, err := os.Stat(p)
	if err != nil || info.IsDir() || info.Size() > 64<<20 || info.ModTime().Before(since) {
		return nil
	}
	b, err := os.ReadFile(p)
	if err != nil || !isImageData(b) {
		return nil
	}
	return b
}
