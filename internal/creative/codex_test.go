package creative

import (
	"context"
	"errors"
	"image/color"
	"testing"

	"kleos/internal/model"
)

func TestCodexProviderStatus(t *testing.T) {
	no := false
	cases := []struct {
		st   CodexState
		want string
	}{
		{CodexState{Detecting: true}, "not_installed"},
		{CodexState{}, "not_installed"},
		{CodexState{Installed: true, LoggedIn: &no}, "error"},
		{CodexState{Installed: true, Version: "0.145.0"}, "ready"},
	}
	for _, c := range cases {
		st := c.st
		p := codexProvider(Config{CodexState: func() CodexState { return st }, CodexImages: func(context.Context, string, []byte, int, func(int, int)) ([][]byte, error) { return nil, nil }})
		if p.Status != c.want || p.Kind != model.KindImage || p.ID != ProviderCodex || p.Free == "" {
			t.Errorf("%+v: status %q (%s), want %q", c.st, p.Status, p.StatusText, c.want)
		}
	}
	if p := codexProvider(Config{}); p.Status != "not_installed" {
		t.Errorf("without the CLI hooks: %q", p.Status)
	}
}

func TestGenerateCodex(t *testing.T) {
	var gotPrompt string
	var gotRef []byte
	svc, log := newTestService(t, Config{
		CodexState: func() CodexState { return CodexState{Installed: true} },
		CodexImages: func(_ context.Context, prompt string, ref []byte, n int, progress func(int, int)) ([][]byte, error) {
			gotPrompt, gotRef = prompt, ref
			out := [][]byte{}
			for i := 0; i < n; i++ {
				out = append(out, pngBytes(t, 1536, 864, color.RGBA{R: 200, A: 255}))
				progress(i+1, n)
			}
			return out, nil
		},
	}, nil)
	imgs, err := svc.GenerateImages(context.Background(), ImageRequest{Provider: ProviderCodex, Prompt: "a face", NegativePrompt: "text", Count: 2, Reference: []byte("ref")}, nil)
	if err != nil || len(imgs) != 2 {
		t.Fatalf("imgs %d err %v", len(imgs), err)
	}
	for _, g := range imgs {
		checkSaved(t, svc.conf().MediaDir, g)
		if g.Provider != ProviderCodex || g.Width != ThumbWidth || g.Height != ThumbHeight {
			t.Errorf("image %+v", g)
		}
	}
	if gotPrompt != clickBrief+"a face\n\nAvoid: text" || string(gotRef) != "ref" {
		t.Errorf("prompt %q ref %q", gotPrompt, gotRef)
	}
	if evs := log.all(); len(evs) != 1 || !evs[0].OK || evs[0].Provider != ProviderCodex || evs[0].CostUSD != 0 {
		t.Errorf("usage %+v", evs)
	}

	fail, _ := newTestService(t, Config{
		CodexState: func() CodexState { return CodexState{Installed: true} },
		CodexImages: func(context.Context, string, []byte, int, func(int, int)) ([][]byte, error) {
			return nil, errors.New("not signed in - run `codex login`")
		},
	}, nil)
	if _, err := fail.GenerateImages(context.Background(), ImageRequest{Provider: ProviderCodex, Prompt: "x"}, nil); err == nil {
		t.Fatal("the Codex error must reach the caller")
	}
}
