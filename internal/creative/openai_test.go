package creative

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image/color"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"kleos/internal/model"
)

func TestOpenAIGenerate(t *testing.T) {
	img := pngBytes(t, 48, 27, color.RGBA{200, 30, 30, 255})
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/images/generations" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer sk-test-1234" {
			t.Errorf("auth = %q", r.Header.Get("Authorization"))
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		b64 := base64.StdEncoding.EncodeToString(img)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"created":1,"quality":"high","size":"1536x864","data":[{"b64_json":"`+b64+`"},{"b64_json":"`+b64+`"}],
			"usage":{"input_tokens":50,"output_tokens":3000,"input_tokens_details":{"text_tokens":50,"image_tokens":0}}}`)
	}))
	defer srv.Close()

	svc, log := newTestService(t, Config{}, map[string]model.AIProviderConfig{
		"openai": {ID: "openai", Enabled: true, APIKey: "sk-test-1234", BaseURL: srv.URL}, // no path -> /v1 appended
	})
	imgs, err := svc.GenerateImages(context.Background(), ImageRequest{
		Provider: ProviderOpenAI, Prompt: "A shocked chef", NegativePrompt: "text", Count: 2, User: "maria",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(imgs) != 2 {
		t.Fatalf("got %d images", len(imgs))
	}
	for _, g := range imgs {
		checkSaved(t, svc.conf().MediaDir, g)
		if g.Provider != ProviderOpenAI || g.Model != DefaultOpenAIImageModel || g.Prompt != "A shocked chef" {
			t.Errorf("image meta = %+v", g)
		}
	}
	want := map[string]any{"model": DefaultOpenAIImageModel, "n": float64(2), "size": "1536x864", "quality": "high"}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("body[%s] = %v, want %v", k, got[k], v)
		}
	}
	if p, _ := got["prompt"].(string); !strings.Contains(p, "A shocked chef") || !strings.Contains(p, "Avoid: text") {
		t.Errorf("prompt = %q", p)
	}
	evs := log.all()
	if len(evs) != 1 {
		t.Fatalf("usage events = %d, want 1", len(evs))
	}
	ev := evs[0]
	wantCost := (50*5.0 + 3000*30.0) / 1e6
	if !ev.OK || ev.Mode != "image" || ev.Task != model.TaskThumbnailImage || ev.User != "maria" || math.Abs(ev.CostUSD-wantCost) > 1e-9 {
		t.Errorf("usage = %+v (want cost %v)", ev, wantCost)
	}
}

func TestOpenAIEditsMultipart(t *testing.T) {
	ref := pngBytes(t, 32, 18, color.White)
	out := pngBytes(t, 32, 18, color.Black)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/custom/v1/images/edits" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Fatal(err)
		}
		if r.FormValue("model") != "gpt-image-1.5" || r.FormValue("size") != "1536x1024" || r.FormValue("quality") != "medium" || r.FormValue("n") != "1" {
			t.Errorf("form = %v", r.MultipartForm.Value)
		}
		files := r.MultipartForm.File["image[]"]
		if len(files) != 1 || files[0].Header.Get("Content-Type") != "image/png" {
			t.Fatalf("image[] parts = %v", files)
		}
		_, _ = io.WriteString(w, `{"data":[{"b64_json":"`+base64.StdEncoding.EncodeToString(out)+`"}]}`)
	}))
	defer srv.Close()
	svc, log := newTestService(t, Config{}, map[string]model.AIProviderConfig{
		"openai": {APIKey: "k"},
		// The image provider's own config overrides base URL.
		ProviderOpenAI: {ID: ProviderOpenAI, Enabled: true, BaseURL: srv.URL + "/custom/v1"},
	})
	imgs, err := svc.GenerateImages(context.Background(), ImageRequest{
		Provider: ProviderOpenAI, Model: "gpt-image-1.5", Prompt: "same face, bigger text", Reference: ref,
		Params: map[string]any{"quality": "medium"},
	}, nil)
	if err != nil || len(imgs) != 1 {
		t.Fatalf("imgs=%v err=%v", imgs, err)
	}
	// No usage in the response: per-image estimate for gpt-image-1.5 medium.
	if ev := log.all()[0]; math.Abs(ev.CostUSD-0.05) > 1e-9 {
		t.Errorf("cost = %v, want 0.05", ev.CostUSD)
	}
}

func TestOpenAIErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"error":{"message":"Your request was rejected by the safety system.","type":"image_generation_user_error","code":"moderation_blocked"}}`)
	}))
	defer srv.Close()
	svc, log := newTestService(t, Config{}, map[string]model.AIProviderConfig{"openai": {APIKey: "k", BaseURL: srv.URL + "/v1"}})
	_, err := svc.GenerateImages(context.Background(), ImageRequest{Provider: ProviderOpenAI, Prompt: "x"}, nil)
	if err == nil || !strings.Contains(err.Error(), "moderation_blocked") || !strings.Contains(err.Error(), "safety system") {
		t.Fatalf("err = %v", err)
	}
	if evs := log.all(); len(evs) != 1 || evs[0].OK || evs[0].Error == "" {
		t.Errorf("usage = %+v", evs)
	}

	noKey, _ := newTestService(t, Config{}, nil)
	if _, err := noKey.GenerateImages(context.Background(), ImageRequest{Provider: ProviderOpenAI, Prompt: "x"}, nil); !errors.Is(err, ErrNotConfigured) {
		t.Errorf("missing key err = %v", err)
	}
	if _, err := noKey.GenerateImages(context.Background(), ImageRequest{Provider: ProviderOpenAI}, nil); err == nil {
		t.Error("empty prompt accepted")
	}
}

func TestOpenAIHelpers(t *testing.T) {
	tests := []struct{ in, want string }{
		{"https://api.openai.com", "https://api.openai.com/v1"},
		{"https://api.openai.com/", "https://api.openai.com/v1"},
		{"https://api.openai.com/v1/", "https://api.openai.com/v1"},
		{"https://proxy.local/openai/v1", "https://proxy.local/openai/v1"},
	}
	for _, tt := range tests {
		if got := normalizeOpenAIBase(tt.in); got != tt.want {
			t.Errorf("normalizeOpenAIBase(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
	sizes := map[string]string{"gpt-image-2.5-flare": "1536x864", "gpt-image-2": "1536x864", "gpt-image-1.5": "1536x1024", "gpt-image-1-mini": "1536x1024"}
	for m, want := range sizes {
		if got := openAISize(m); got != want {
			t.Errorf("openAISize(%s) = %s, want %s", m, got, want)
		}
	}
	costs := []struct {
		model, quality string
		want           float64
	}{
		{"gpt-image-2.5-flare", "high", 0.041},
		{"gpt-image-2.5-sunburst", "max", 0.165},
		{"gpt-image-2", "high", 0.165},
		{"gpt-image-1-mini", "low", 0.0032},
		{"gpt-image-2.5-flare", "auto", 0.041},
	}
	for _, c := range costs {
		if got := OpenAIImageCost(c.model, c.quality, 1, 0, 0, 0); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("cost(%s,%s) = %v, want %v", c.model, c.quality, got, c.want)
		}
	}
}
