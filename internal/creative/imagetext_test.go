package creative

import (
	"context"
	"image/color"
	"strings"
	"testing"
)

func TestWithImageText(t *testing.T) {
	if got := withImageText("a chef", "  ", "bold"); got != "a chef" {
		t.Fatalf("no text must keep the prompt: %q", got)
	}
	got := withImageText("a chef, close-up\n", ` "ΠΟΣΟ   ΚΟΣΤΙΖΕΙ;" `, "")
	for _, want := range []string{
		"a chef, close-up\n\nTEXT IN THE IMAGE",
		`one time: "ΠΟΣΟ ΚΟΣΤΙΖΕΙ;"`,
		"The text is Greek",
		"Style: " + DefaultTextStyle,
		"bottom-right corner free",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("prompt misses %q:\n%s", want, got)
		}
	}
	en := withImageText("a car", "0 TO 100", "yellow, top-left")
	if strings.Contains(en, "Greek") || !strings.Contains(en, "Style: yellow, top-left") {
		t.Errorf("english text: %s", en)
	}
	long := withImageText("x", strings.Repeat("A", 200), "")
	if strings.Contains(long, strings.Repeat("A", maxImageText+1)) {
		t.Error("the text must be cut to the maximum length")
	}
}

func TestGenerateWithImageText(t *testing.T) {
	var got string
	svc, _ := newTestService(t, Config{
		CodexState: func() CodexState { return CodexState{Installed: true} },
		CodexImages: func(_ context.Context, prompt string, _ []byte, n int, _ func(int, int)) ([][]byte, error) {
			got = prompt
			return [][]byte{pngBytes(t, 1536, 864, color.RGBA{B: 200, A: 255})}, nil
		},
	}, nil)
	imgs, err := svc.GenerateImages(context.Background(), ImageRequest{Provider: ProviderCodex, Prompt: "a face", Text: "ΤΟ ΤΕΛΟΣ", TextStyle: "red capitals", Count: 1}, nil)
	if err != nil || len(imgs) != 1 {
		t.Fatalf("imgs %d err %v", len(imgs), err)
	}
	if !strings.Contains(got, `"ΤΟ ΤΕΛΟΣ"`) || !strings.Contains(got, "Style: red capitals") {
		t.Fatalf("the generator did not get the text: %s", got)
	}
	if g := imgs[0]; g.Prompt != "a face" || g.Text != "ΤΟ ΤΕΛΟΣ" || g.Style != "red capitals" {
		t.Errorf("the image must keep the prompt as written and the text: %+v", g)
	}
	if !strings.HasPrefix(got, clickBrief) {
		t.Error("API generators get the click brief first")
	}
}

// Keep mode: the generator edits the picture (colors, contrast, text) and
// does not get the "design a thumbnail" brief that makes it redraw.
func TestKeepModePrompt(t *testing.T) {
	var got string
	svc, _ := newTestService(t, Config{
		CodexState: func() CodexState { return CodexState{Installed: true} },
		CodexImages: func(_ context.Context, prompt string, _ []byte, n int, _ func(int, int)) ([][]byte, error) {
			got = prompt
			return [][]byte{pngBytes(t, 1536, 864, color.RGBA{G: 200, A: 255})}, nil
		},
	}, nil)
	ref := pngBytes(t, 1280, 720, color.RGBA{R: 90, A: 255})
	imgs, err := svc.GenerateImages(context.Background(), ImageRequest{Provider: ProviderCodex, Prompt: "Make the colors a bit richer.",
		Text: "HIGHLIGHTS", Mode: ModeKeep, Reference: ref, Count: 1}, nil)
	if err != nil || len(imgs) != 1 {
		t.Fatalf("imgs %d err %v", len(imgs), err)
	}
	for _, want := range []string{"Edit the attached image. It must stay the same picture", "Make the colors a bit richer.", `TEXT TO ADD: put exactly this text on the picture, letter for letter, one time: "HIGHLIGHTS"`, "never over a face", "Everything else in the picture stays unchanged."} {
		if !strings.Contains(got, want) {
			t.Errorf("keep prompt misses %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "Design a YouTube thumbnail") || strings.Contains(got, "No other words, letters") {
		t.Errorf("keep mode must not ask for a new design:\n%s", got)
	}
	if imgs[0].Prompt != "Make the colors a bit richer." {
		t.Errorf("the image must keep the prompt as written: %q", imgs[0].Prompt)
	}

	// Redesign mode (and keep without a picture) still uses the click brief.
	_, _ = svc.GenerateImages(context.Background(), ImageRequest{Provider: ProviderCodex, Prompt: "x", Mode: ModeRedesign, Reference: ref, Count: 1}, nil)
	if !strings.HasPrefix(got, clickBrief) {
		t.Errorf("redesign must use the click brief:\n%s", got)
	}
	_, _ = svc.GenerateImages(context.Background(), ImageRequest{Provider: ProviderCodex, Prompt: "x", Mode: ModeKeep, Count: 1}, nil)
	if !strings.HasPrefix(got, clickBrief) {
		t.Errorf("keep without a picture is a normal generation:\n%s", got)
	}
}

func TestKeepModeHighFidelity(t *testing.T) {
	ref := []byte("ref")
	r := newOpenAIImageRequest(openAICreds{model: "gpt-image-1.5"}, ImageRequest{Prompt: "x", Count: 1, Mode: ModeKeep, Reference: ref})
	if r.Extra["input_fidelity"] != "high" {
		t.Fatalf("gpt-image-1 keep edit must use high input fidelity: %v", r.Extra)
	}
	r = newOpenAIImageRequest(openAICreds{model: "gpt-image-2.5-flare"}, ImageRequest{Prompt: "x", Count: 1, Mode: ModeKeep, Reference: ref})
	if _, ok := r.Extra["input_fidelity"]; ok {
		t.Fatal("other models do not know input_fidelity")
	}
}

// An old saved default (gpt-image-1, retired) moves to the current model.
func TestRetiredOpenAIImageModel(t *testing.T) {
	for saved, want := range map[string]string{"": DefaultOpenAIImageModel, "gpt-image-1": DefaultOpenAIImageModel, "DALL-E-3": DefaultOpenAIImageModel, "gpt-image-2": "gpt-image-2", "gpt-image-1.5": "gpt-image-1.5"} {
		if got := currentOpenAIImageModel(saved); got != want {
			t.Errorf("%q -> %q, want %q", saved, got, want)
		}
	}
}
