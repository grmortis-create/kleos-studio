package creative

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"image/color"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"kleos/internal/model"
)

func TestGeminiGenerate(t *testing.T) {
	thought := base64.StdEncoding.EncodeToString(pngBytes(t, 10, 10, color.Black))
	final := base64.StdEncoding.EncodeToString(pngBytes(t, 64, 36, color.RGBA{0, 120, 255, 255}))
	ref := pngBytes(t, 20, 20, color.White)
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/v1beta/models/gemini-nano-banana-2.1:generateContent" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if r.Header.Get("x-goog-api-key") != "AIza-test" {
			t.Errorf("api key header = %q", r.Header.Get("x-goog-api-key"))
		}
		var body struct {
			Contents []struct {
				Parts []struct {
					Text       string `json:"text"`
					InlineData *struct {
						MimeType string `json:"mime_type"`
						Data     string `json:"data"`
					} `json:"inline_data"`
				} `json:"parts"`
			} `json:"contents"`
			GenerationConfig struct {
				ResponseModalities []string          `json:"responseModalities"`
				ImageConfig        map[string]string `json:"imageConfig"`
			} `json:"generationConfig"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		parts := body.Contents[0].Parts
		if len(parts) != 2 || !strings.HasSuffix(parts[0].Text, "Greek salad, bold colors") || !strings.HasPrefix(parts[0].Text, clickBrief) || parts[1].InlineData == nil || parts[1].InlineData.MimeType != "image/png" {
			t.Errorf("parts = %+v", parts)
		}
		gc := body.GenerationConfig
		if len(gc.ResponseModalities) != 1 || gc.ResponseModalities[0] != "IMAGE" || gc.ImageConfig["aspectRatio"] != "16:9" || gc.ImageConfig["imageSize"] != "1K" {
			t.Errorf("generationConfig = %+v", gc)
		}
		_, _ = io.WriteString(w, `{"candidates":[{"content":{"parts":[
			{"text":"thinking...","thought":true},
			{"inlineData":{"mimeType":"image/png","data":"`+thought+`"},"thought":true},
			{"inlineData":{"mimeType":"image/png","data":"`+final+`"}}]},"finishReason":"STOP"}],
			"usageMetadata":{"promptTokenCount":300,"candidatesTokenCount":1120,"totalTokenCount":1420}}`)
	}))
	defer srv.Close()
	svc, log := newTestService(t, Config{}, map[string]model.AIProviderConfig{"gemini": {APIKey: "AIza-test", BaseURL: srv.URL}})
	var lastP float64
	imgs, err := svc.GenerateImages(context.Background(), ImageRequest{
		Provider: ProviderGemini, Prompt: "Greek salad, bold colors", Count: 3, Reference: ref,
	}, func(p float64, msg string) { lastP = p })
	if err != nil {
		t.Fatal(err)
	}
	if len(imgs) != 3 || calls.Load() != 3 {
		t.Fatalf("images=%d calls=%d, want 3/3", len(imgs), calls.Load())
	}
	for _, g := range imgs {
		checkSaved(t, svc.conf().MediaDir, g)
		if g.Width != 64 && g.Width != ThumbWidth { // stub keeps the input; real converter makes 1280
			t.Errorf("picked the thought image (width %d)", g.Width)
		}
	}
	if lastP != 1 {
		t.Errorf("final progress = %v", lastP)
	}
	evs := log.all()
	if len(evs) != 3 {
		t.Fatalf("usage events = %d, want 3 (one per call)", len(evs))
	}
	for _, ev := range evs {
		if !ev.OK || ev.Provider != ProviderGemini || ev.InTokens != 300 || ev.CostUSD < 0.0336 || ev.CostUSD > 0.035 {
			t.Errorf("usage = %+v", ev)
		}
	}
}

func TestParseGeminiImage(t *testing.T) {
	img := base64.StdEncoding.EncodeToString([]byte("PNGDATA"))
	tests := []struct {
		name    string
		body    string
		want    string
		wantErr string
	}{
		{"camelCase", `{"candidates":[{"content":{"parts":[{"inlineData":{"mimeType":"image/png","data":"` + img + `"}}]}}]}`, "PNGDATA", ""},
		{"snake_case", `{"candidates":[{"content":{"parts":[{"inline_data":{"mime_type":"image/jpeg","data":"` + img + `"}}]}}]}`, "PNGDATA", ""},
		{"blocked prompt", `{"promptFeedback":{"blockReason":"SAFETY"}}`, "", "prompt blocked (SAFETY)"},
		{"text only", `{"candidates":[{"content":{"parts":[{"text":"I can't make that"}]},"finishReason":"IMAGE_SAFETY"}]}`, "", "IMAGE_SAFETY"},
		{"only thoughts", `{"candidates":[{"content":{"parts":[{"thought":true,"inlineData":{"mimeType":"image/png","data":"` + img + `"}}]}}]}`, "", "no image returned"},
		{"api error", `{"error":{"code":404,"message":"model not found","status":"NOT_FOUND"}}`, "", "model not found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var resp geminiResponse
			if err := json.Unmarshal([]byte(tt.body), &resp); err != nil {
				t.Fatal(err)
			}
			b, err := parseGeminiImage(resp)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil || string(b) != tt.want {
				t.Fatalf("got %q, %v", b, err)
			}
		})
	}
}

func TestGeminiHTTPErrorAndCost(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"error":{"code":400,"message":"API key not valid","status":"INVALID_ARGUMENT"}}`)
	}))
	defer srv.Close()
	svc, log := newTestService(t, Config{}, map[string]model.AIProviderConfig{"gemini": {APIKey: "bad", BaseURL: srv.URL + "/v1beta"}})
	_, err := svc.GenerateImages(context.Background(), ImageRequest{Provider: ProviderGemini, Prompt: "x", Model: "gemini-3-pro-image"}, nil)
	if err == nil || !strings.Contains(err.Error(), "API key not valid") {
		t.Fatalf("err = %v", err)
	}
	if evs := log.all(); len(evs) != 1 || evs[0].OK || evs[0].Model != "gemini-3-pro-image" {
		t.Errorf("usage = %+v", evs)
	}
	costs := []struct {
		model, size string
		want        float64
	}{
		{"gemini-nano-banana-2.1", "2K", 0.0504},
		{"gemini-3-pro-image", "1K", 0.134},
		{"gemini-3-pro-image-preview", "4K", 0.24},
		{"gemini-3.1-flash-lite-image", "", 0.0336},
		{"gemini-3.1-flash-image", "512", 0.045},
	}
	for _, c := range costs {
		if got := GeminiImageCost(c.model, c.size, 0); got != c.want {
			t.Errorf("GeminiImageCost(%s,%s) = %v, want %v", c.model, c.size, got, c.want)
		}
	}
}
