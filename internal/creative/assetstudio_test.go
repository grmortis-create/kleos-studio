package creative

import (
	"context"
	"encoding/json"
	"image/color"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"

	"kleos/internal/model"
)

const fakeAssetProviders = `[
 {"id":"placeholder-image","name":"Procedural (no-key)","stage":"image2d","kind":"local","requires_key":false,"available":true,"available_reason":""},
 {"id":"comfyui","name":"ComfyUI","stage":"image2d","kind":"local","requires_key":false,"available":false,"available_reason":"Start ComfyUI"},
 {"id":"diffusers","name":"Local Diffusers","stage":"image2d","kind":"local","requires_key":false,"available":true,"available_reason":""},
 {"id":"openai-image","name":"OpenAI GPT Image 2","stage":"image2d","kind":"api","requires_key":true,"available":false,"available_reason":"Add key"}
]`

func TestAssetStudioGenerate(t *testing.T) {
	img := pngBytes(t, 64, 64, color.RGBA{255, 200, 0, 255})
	var polls atomic.Int32
	var job map[string]any
	mux := http.NewServeMux()
	mux.HandleFunc("/api/providers", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("stage") != "image2d" {
			t.Errorf("stage = %q", r.URL.Query().Get("stage"))
		}
		_, _ = io.WriteString(w, fakeAssetProviders)
	})
	mux.HandleFunc("/api/jobs", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s", r.Method)
		}
		_ = json.NewDecoder(r.Body).Decode(&job)
		_, _ = io.WriteString(w, `{"id":"j1","stage":"image2d","provider_id":"diffusers","status":"queued","progress":0,"step":"","outputs":[]}`)
	})
	mux.HandleFunc("/api/jobs/j1", func(w http.ResponseWriter, r *http.Request) {
		if polls.Add(1) < 2 {
			_, _ = io.WriteString(w, `{"id":"j1","status":"running","progress":0.5,"step":"denoising","outputs":[]}`)
			return
		}
		_, _ = io.WriteString(w, `{"id":"j1","status":"succeeded","progress":1,"step":"done","cost":0.0,"outputs":[{"id":"a1","name":"x.png","stage":"image2d","type":"image","path":"C:\\nope\\x.png"}]}`)
	})
	mux.HandleFunc("/api/assets/a1/file", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(img)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	svc, log := newTestService(t, Config{AssetStudioURL: srv.URL}, nil)
	imgs, err := svc.GenerateImages(context.Background(), ImageRequest{Provider: ProviderAssetStudio, Prompt: "logo", NegativePrompt: "blur", Seed: 9}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(imgs) != 1 || imgs[0].Model != "diffusers" {
		t.Fatalf("imgs = %+v", imgs)
	}
	checkSaved(t, svc.conf().MediaDir, imgs[0])
	params, _ := job["params"].(map[string]any)
	if job["stage"] != "image2d" || job["provider_id"] != "diffusers" || params["prompt"] != "logo" || params["negative"] != "blur" ||
		params["width"] != float64(1344) || params["height"] != float64(768) || params["seed"] != float64(9) {
		t.Errorf("job body = %v", job)
	}
	if evs := log.all(); len(evs) != 1 || !evs[0].OK || evs[0].Provider != ProviderAssetStudio || evs[0].Model != "diffusers" {
		t.Errorf("usage = %+v", evs)
	}
}

func TestAssetStudioJobFailure(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/jobs", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"id":"j2","status":"failed","error":"CUDA out of memory","error_hint":"lower the resolution"}`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	svc, _ := newTestService(t, Config{AssetStudioURL: srv.URL}, nil)
	_, err := svc.GenerateImages(context.Background(), ImageRequest{Provider: ProviderAssetStudio, Model: "diffusers", Prompt: "x"}, nil)
	if err == nil || err.Error() != "creative: Asset Studio job j2: CUDA out of memory (lower the resolution)" {
		t.Fatalf("err = %v", err)
	}
}

func TestProvidersStatus(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/providers", func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, fakeAssetProviders) })
	assets := httptest.NewServer(mux)
	defer assets.Close()
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	closed := "http://" + l.Addr().String()
	l.Close()

	svc, _ := newTestService(t, Config{AssetStudioURL: assets.URL, ComfyURL: closed}, map[string]model.AIProviderConfig{
		"openai":       {ID: "openai", Enabled: true, APIKey: "sk-abcdefgh1234"},
		ProviderGemini: {ID: ProviderGemini, Enabled: false},
	})
	ps := svc.Providers(context.Background())
	if len(ps) != 5 {
		t.Fatalf("providers = %d", len(ps))
	}
	byID := map[string]model.AIProvider{}
	for _, p := range ps {
		byID[p.ID] = p
	}
	if p := byID[ProviderOpenAI]; p.Status != "ready" || !p.HasKey || p.KeyHint != "...1234" || p.Kind != model.KindImage || p.DefaultModel != DefaultOpenAIImageModel {
		t.Errorf("openai = %+v", p)
	}
	if p := byID[ProviderGemini]; p.Status != "disabled" || p.Enabled {
		t.Errorf("gemini = %+v", p)
	}
	if p := byID[ProviderComfy]; p.Status != "offline" || p.Kind != model.KindLocal || len(p.Capabilities) != 2 {
		t.Errorf("comfy = %+v", p)
	}
	p := byID[ProviderAssetStudio]
	if p.Status != "ready" || p.DefaultModel != "diffusers" || len(p.Models) != 4 || p.Kind != model.KindLocal {
		t.Errorf("asset studio = %+v", p)
	}

	noKeys, _ := newTestService(t, Config{AssetStudioURL: closed, ComfyURL: closed}, nil)
	for _, p := range noKeys.Providers(context.Background()) {
		want := map[string]string{ProviderOpenAI: "missing_key", ProviderGemini: "missing_key", ProviderComfy: "offline", ProviderAssetStudio: "offline", ProviderCodex: "not_installed"}[p.ID]
		if p.Status != want {
			t.Errorf("%s status = %s, want %s", p.ID, p.Status, want)
		}
	}
}

// TestLiveAssetStudioProviders lists the real Asset Studio providers (GET only).
func TestLiveAssetStudioProviders(t *testing.T) {
	if testing.Short() {
		t.Skip("live check skipped in -short mode")
	}
	svc, _ := newTestService(t, Config{}, nil)
	list, err := svc.AssetStudioProviders(context.Background())
	if err != nil {
		t.Skip("Asset Studio not running: ", err)
	}
	if len(list) == 0 {
		t.Fatal("no image2d providers")
	}
	for _, p := range list {
		t.Logf("asset studio provider %-18s available=%v %s", p.ID, p.Available, p.AvailableReason)
	}
}

// TestLiveAssetStudioGeneration runs ONE small generation with the no-key
// procedural provider. Opt-in: KLEOS_LIVE_ASSET_STUDIO_GEN=1.
func TestLiveAssetStudioGeneration(t *testing.T) {
	if testing.Short() || os.Getenv("KLEOS_LIVE_ASSET_STUDIO_GEN") != "1" {
		t.Skip("set KLEOS_LIVE_ASSET_STUDIO_GEN=1 to run one live generation")
	}
	svc, log := newTestService(t, Config{}, nil)
	imgs, err := svc.GenerateImages(context.Background(), ImageRequest{
		Provider: ProviderAssetStudio, Model: "placeholder-image", Prompt: "kleos studio test emblem",
		Width: 256, Height: 256, Seed: 7,
	}, func(p float64, msg string) { t.Logf("%.0f%% %s", p*100, msg) })
	if err != nil {
		t.Fatal(err)
	}
	checkSaved(t, svc.conf().MediaDir, imgs[0])
	t.Logf("image %+v usage %+v", imgs[0], log.all())
}
