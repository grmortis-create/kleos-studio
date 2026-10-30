package ai

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func tinyPNG(t testing.TB) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 32, 18))
	img.Set(1, 1, color.RGBA{R: 255, A: 255})
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// TestCodexImageHelper is not a real test: it is the fake `codex exec`
// started by runCodexImage in the tests below.
func TestCodexImageHelper(t *testing.T) {
	mode := os.Getenv("KLEOS_CODEX_FAKE")
	if mode == "" {
		return
	}
	in := make([]byte, 64<<10)
	n, _ := os.Stdin.Read(in)
	if !strings.Contains(string(in[:n]), "image generation tool") {
		fmt.Println(`{"type":"turn.failed","error":{"message":"prompt missing"}}`)
		os.Exit(1)
	}
	const thread = "019a-test-thread"
	fmt.Printf(`{"type":"thread.started","thread_id":%q}`+"\n", thread)
	pic := tinyPNG(t)
	switch mode {
	case "workdir":
		cwd, _ := os.Getwd()
		p := filepath.Join(cwd, "thumbnail.png")
		_ = os.WriteFile(p, pic, 0o600)
		msg, _ := json.Marshal("SAVED: " + p)
		fmt.Printf(`{"type":"item.completed","item":{"type":"agent_message","text":%s}}`+"\n", msg)
	case "home":
		d := filepath.Join(os.Getenv("CODEX_HOME"), "generated_images", thread)
		_ = os.MkdirAll(d, 0o755)
		_ = os.WriteFile(filepath.Join(d, "ig_1.png"), pic, 0o600)
		fmt.Println(`{"type":"item.completed","item":{"type":"agent_message","text":"Done."}}`)
	case "inline":
		fmt.Printf(`{"type":"item.completed","item":{"type":"image_generation","result":%q}}`+"\n", base64.StdEncoding.EncodeToString(append(pic, make([]byte, 3000)...)))
	case "unauthorized":
		fmt.Println(`{"type":"turn.failed","error":{"message":"unexpected status 401 Unauthorized"}}`)
		os.Exit(1)
	case "none":
		fmt.Println(`{"type":"item.completed","item":{"type":"agent_message","text":"I can not make images here."}}`)
	}
	fmt.Println(`{"type":"turn.completed","usage":{"input_tokens":10,"output_tokens":5}}`)
	os.Exit(0)
}

func fakeCodex(t *testing.T, mode string) {
	t.Helper()
	t.Setenv("KLEOS_CODEX_FAKE", mode)
	t.Setenv("CODEX_HOME", t.TempDir())
	old := codexImageCommand
	codexImageCommand = func(bin string, args []string) (string, []string) {
		return bin, append([]string{"-test.run=^TestCodexImageHelper$", "--"}, args...)
	}
	t.Cleanup(func() { codexImageCommand = old })
}

func TestCodexImageRuns(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"workdir", "home", "inline"} {
		t.Run(mode, func(t *testing.T) {
			fakeCodex(t, mode)
			img, err := runCodexImage(context.Background(), exe, "", "a red dot", nil)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.HasPrefix(img, []byte("\x89PNG")) {
				t.Fatalf("not the PNG: %d bytes", len(img))
			}
		})
	}
	t.Run("unauthorized", func(t *testing.T) {
		fakeCodex(t, "unauthorized")
		_, err := runCodexImage(context.Background(), exe, "", "x", nil)
		if !errors.Is(err, ErrNotConfigured) || !strings.Contains(err.Error(), "codex login") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("no image", func(t *testing.T) {
		fakeCodex(t, "none")
		_, err := runCodexImage(context.Background(), exe, "", "x", []byte("\xFF\xD8\xFF\xE0 fake jpeg reference"))
		if err == nil || !strings.Contains(err.Error(), "without an image") || !strings.Contains(err.Error(), "I can not make images") {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestCodexImageArgs(t *testing.T) {
	args := codexImageArgs(`C:\tmp\run`, `C:\tmp\run\last.txt`, "gpt-5.5", `C:\tmp\run\reference.jpg`)
	for _, want := range []string{"exec", "--skip-git-repo-check", "workspace-write", "image_generation", "--json"} {
		if !slices.Contains(args, want) {
			t.Fatalf("args %v miss %q", args, want)
		}
	}
	if args[len(args)-2] != "-i" {
		t.Fatalf("the reference must be last: %v", args)
	}
	if slices.Contains(codexImageArgs("d", "l", "", ""), "-m") {
		t.Fatal("no -m without a model")
	}
}

func TestPickCodexImageSkipsOldFiles(t *testing.T) {
	home := t.TempDir()
	gen := filepath.Join(home, "generated_images", "other-session")
	_ = os.MkdirAll(gen, 0o755)
	old := filepath.Join(gen, "old.png")
	_ = os.WriteFile(old, tinyPNG(t), 0o600)
	past := time.Now().Add(-time.Hour)
	_ = os.Chtimes(old, past, past)
	if img := pickCodexImage(t.TempDir(), "", codexImageRun{}, home, time.Now()); img != nil {
		t.Fatal("an image of an earlier session must not be used")
	}
	_ = os.WriteFile(filepath.Join(gen, "new.png"), tinyPNG(t), 0o600)
	if img := pickCodexImage(t.TempDir(), "", codexImageRun{}, home, time.Now().Add(-time.Minute)); img == nil {
		t.Fatal("the new image was not found")
	}
	if got := savedPaths("ok\nSAVED: `" + `C:\x\thumbnail.png` + "`\n"); len(got) != 1 || got[0] != `C:\x\thumbnail.png` {
		t.Fatalf("saved paths %v", got)
	}
}

// The SAVED line of the agent finds an image outside the working folder.
func TestCodexImageSavedLine(t *testing.T) {
	p := filepath.Join(t.TempDir(), "out.png")
	_ = os.WriteFile(p, tinyPNG(t), 0o600)
	msg, _ := json.Marshal("Done.\nSAVED: " + p)
	run := scanCodexImageEvents([]byte(`{"type":"item.completed","item":{"type":"agent_message","text":` + string(msg) + `}}`))
	run.paths = append(run.paths, savedPaths(run.text)...)
	if img := pickCodexImage(t.TempDir(), "", run, "", time.Now().Add(-time.Minute)); img == nil {
		t.Fatalf("image not found from %q", run.text)
	}
}
