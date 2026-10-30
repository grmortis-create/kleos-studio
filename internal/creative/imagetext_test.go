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
