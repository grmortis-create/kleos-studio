package creative

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestFillWorkflowTypedValues(t *testing.T) {
	tpl := []byte(`{
	  "3": {"class_type": "KSampler", "inputs": {"seed": "{{seed}}", "steps": "{{ steps }}", "cfg": "{{cfg}}",
	        "denoise": {{denoise}}, "model": "{{model_link}}", "sampler_name": "{{sampler}}"}},
	  "6": {"class_type": "CLIPTextEncode", "inputs": {"text": "{{prompt}}, cinematic, seed {{seed}}"}},
	  "9": {"class_type": "SaveImage", "inputs": {"filename_prefix": "kleos/{{seed}}_{{flag}}", "images": ["8", 0]}}
	}`)
	out, err := FillWorkflow(tpl, map[string]any{
		"seed":       int64(123456789012),
		"steps":      "28", // numeric string -> number for known numeric names
		"cfg":        6.5,
		"denoise":    0.6,
		"model_link": []any{"4", 0},
		"sampler":    "dpmpp_2m",
		"prompt":     `chef says "wow" & <smiles>`,
		"flag":       true,
	})
	if err != nil {
		t.Fatal(err)
	}
	var g map[string]struct {
		Inputs map[string]any `json:"inputs"`
	}
	if err := json.Unmarshal(out, &g); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	ks := g["3"].Inputs
	checks := map[string]any{"seed": float64(123456789012), "steps": float64(28), "cfg": 6.5, "denoise": 0.6, "sampler_name": "dpmpp_2m"}
	for k, want := range checks {
		if ks[k] != want {
			t.Errorf("KSampler.%s = %#v, want %#v", k, ks[k], want)
		}
	}
	if !reflect.DeepEqual(ks["model"], []any{"4", float64(0)}) {
		t.Errorf("link value = %#v", ks["model"])
	}
	if got := g["6"].Inputs["text"]; got != `chef says "wow" & <smiles>, cinematic, seed 123456789012` {
		t.Errorf("text = %q", got)
	}
	if got := g["9"].Inputs["filename_prefix"]; got != "kleos/123456789012_true" {
		t.Errorf("prefix = %q", got)
	}
	if strings.Contains(string(out), `\u0026`) {
		t.Error("HTML escaping should be off")
	}
}

func TestFillWorkflowErrors(t *testing.T) {
	tpl := []byte(`{"1": {"class_type": "X", "inputs": {"a": "{{a}}", "b": "pre {{b}} post"}}}`)
	_, err := FillWorkflow(tpl, map[string]any{})
	if err == nil || !strings.Contains(err.Error(), "a, b") {
		t.Fatalf("err = %v, want missing a, b", err)
	}
	if _, err := FillWorkflow(tpl, map[string]any{"a": []byte{1}, "b": "x"}); err == nil {
		t.Error("raw bytes should be rejected")
	}
	if _, err := FillWorkflow([]byte(`{"1": `), nil); err == nil {
		t.Error("broken JSON accepted")
	}
}

func TestWorkflowPlaceholders(t *testing.T) {
	raw := []byte(`{"a":"{{zeta}}","b":"{{seed}}","c":"{{prompt}}","d":"x {{alpha}} {{prompt}}","e":"{{ width }}"}`)
	got := WorkflowPlaceholders(raw)
	want := []string{"prompt", "width", "seed", "zeta", "alpha"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if got := WorkflowPlaceholders([]byte(`{}`)); got == nil || len(got) != 0 {
		t.Errorf("empty = %#v", got)
	}
}

func TestBuiltinWorkflows(t *testing.T) {
	svc, _ := newTestService(t, Config{}, nil)
	list := svc.ComfyWorkflows()
	if len(list) != 3 {
		t.Fatalf("builtins = %d", len(list))
	}
	want := map[string]struct {
		kind   string
		inputs []string
	}{
		WorkflowTxt2Img:   {"image", []string{"prompt", "negative", "ckpt", "width", "height", "seed", "steps", "cfg", "sampler", "scheduler"}},
		WorkflowImg2Img:   {"image", []string{"prompt", "negative", "image", "ckpt", "width", "height", "seed", "steps", "cfg", "denoise", "sampler", "scheduler"}},
		WorkflowImg2Video: {"video", []string{"image", "ckpt", "width", "height", "length", "fps", "seed", "steps", "cfg", "motion"}},
	}
	for _, w := range list {
		exp, ok := want[w.ID]
		if !ok || !w.Builtin || w.Kind != exp.kind || !reflect.DeepEqual(w.Inputs, exp.inputs) {
			t.Errorf("workflow %+v, want %+v", w, exp)
		}
		// Every builtin fills to a valid, placeholder-free graph with its defaults.
		tpl, err := loadBuiltin(w.ID)
		if err != nil {
			t.Fatal(err)
		}
		vals := map[string]any{"prompt": "p", "negative": "n", "ckpt": "m.safetensors", "image": "in.png", "seed": 1}
		for k, v := range tpl.Defaults {
			vals[k] = v
		}
		out, err := FillWorkflow(tpl.Raw, vals)
		if err != nil {
			t.Errorf("%s: %v", w.ID, err)
			continue
		}
		if strings.Contains(string(out), "{{") {
			t.Errorf("%s: unresolved placeholders", w.ID)
		}
		nodes, err := parseAPIWorkflow(out)
		if err != nil || detectKind(nodes) != exp.kind {
			t.Errorf("%s: parse=%v kind=%s", w.ID, err, detectKind(nodes))
		}
	}
	if err := svc.DeleteWorkflow(WorkflowTxt2Img); !errors.Is(err, ErrBuiltin) {
		t.Errorf("delete builtin err = %v", err)
	}
}

// minimaxLike mirrors the shape of an exported MiniMax H3 first/last-frame
// image-to-video graph (API format, no placeholders).
const minimaxLike = `{
 "8": {"class_type": "MiniMaxH3ImageToVideo", "inputs": {"clip": ["3", 0], "vae": ["4", 0], "first_frame": ["17", 0], "last_frame": ["18", 0],
       "prompt": "Cinematic live-action video.", "width": 608, "height": 352, "length": 124}},
 "11": {"class_type": "BasicScheduler", "inputs": {"model": ["7", 0], "scheduler": "simple", "steps": 20, "denoise": 1.0}},
 "12": {"class_type": "RandomNoise", "inputs": {"noise_seed": 0}},
 "15": {"class_type": "CreateVideo", "inputs": {"images": ["14", 0], "fps": 24.0}},
 "16": {"class_type": "SaveVideo", "inputs": {"video": ["15", 0], "filename_prefix": "video/MiniMax"}},
 "17": {"class_type": "LoadImage", "inputs": {"image": "first_frame.png"}, "_meta": {"title": "CARGAR FIRST FRAME"}},
 "18": {"class_type": "LoadImage", "inputs": {"image": "last_frame.png"}, "_meta": {"title": "CARGAR LAST FRAME"}}
}`

func TestSaveWorkflowImportAutoParameterize(t *testing.T) {
	svc, _ := newTestService(t, Config{}, nil)
	w, err := svc.SaveWorkflow("MiniMax H3 FL2V", "", "first/last frame video", []byte(minimaxLike))
	if err != nil {
		t.Fatal(err)
	}
	if w.ID != "minimax-h3-fl2v" || w.Kind != "video" || w.Builtin || w.File != "minimax-h3-fl2v.json" {
		t.Errorf("saved = %+v", w)
	}
	wantInputs := []string{"prompt", "image", "last_image", "width", "height", "length", "seed", "steps", "denoise"}
	if !reflect.DeepEqual(w.Inputs, wantInputs) {
		t.Errorf("inputs = %v, want %v", w.Inputs, wantInputs)
	}
	defs, err := svc.WorkflowDefaults(w.ID)
	if err != nil {
		t.Fatal(err)
	}
	if defs["image"] != "first_frame.png" || defs["last_image"] != "last_frame.png" || defs["width"] != float64(608) || defs["length"] != float64(124) {
		t.Errorf("defaults = %v", defs)
	}
	// Re-filling with only the defaults reproduces a runnable graph.
	tpl, err := svc.workflow(w.ID)
	if err != nil {
		t.Fatal(err)
	}
	vals := map[string]any{}
	for k, v := range defs {
		vals[k] = v
	}
	vals["seed"] = 42
	vals["prompt"] = "a slow push-in"
	out, err := FillWorkflow(tpl.Raw, vals)
	if err != nil {
		t.Fatal(err)
	}
	var g map[string]struct {
		Inputs map[string]any `json:"inputs"`
	}
	if err := json.Unmarshal(out, &g); err != nil {
		t.Fatal(err)
	}
	if g["8"].Inputs["width"] != float64(608) || g["12"].Inputs["noise_seed"] != float64(42) || g["8"].Inputs["prompt"] != "a slow push-in" {
		t.Errorf("filled graph = %s", out)
	}

	// Listing shows builtins first, then the user workflow.
	list := svc.ComfyWorkflows()
	if len(list) != 4 || list[3].ID != w.ID {
		t.Errorf("list = %+v", list)
	}
	if err := svc.DeleteWorkflow(w.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(svc.conf().WorkflowsDir, w.ID+".meta.json")); !os.IsNotExist(err) {
		t.Error("meta sidecar not removed")
	}
	if err := svc.DeleteWorkflow(w.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("second delete err = %v", err)
	}
}

func TestSaveWorkflowValidation(t *testing.T) {
	svc, _ := newTestService(t, Config{}, nil)
	tests := []struct {
		name, kind, raw, wantErr string
	}{
		{"ui", "", `{"id":"x","last_node_id":3,"nodes":[{"id":1,"type":"KSampler"}],"links":[]}`, "Export (API)"},
		{"not nodes", "", `{"1": {"inputs": {}}}`, "not an API-format node"},
		{"empty", "", `{}`, "no nodes"},
		{"bad kind", "audio", `{"1": {"class_type": "SaveImage", "inputs": {}}}`, "kind must be"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := svc.SaveWorkflow(tt.name, tt.kind, "", []byte(tt.raw))
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("err = %v, want %q", err, tt.wantErr)
			}
		})
	}
	// A /prompt body is unwrapped; bare placeholders are accepted; a name
	// colliding with a builtin gets a suffix.
	w, err := svc.SaveWorkflow("txt2img", "image", "", []byte(`{"prompt": {"1": {"class_type": "KSampler", "inputs": {"seed": {{seed}}}}}, "client_id": "x"}`))
	if err != nil {
		t.Fatal(err)
	}
	if w.ID != "txt2img-custom" || !reflect.DeepEqual(w.Inputs, []string{"seed"}) {
		t.Errorf("saved = %+v", w)
	}
}

func TestSlugify(t *testing.T) {
	tests := map[string]string{
		"MiniMax H3 / FL2V (8GB)": "minimax-h3-fl2v-8gb",
		"  --Hello__World--  ":    "hello-world",
	}
	for in, want := range tests {
		if got := slugify(in); got != want {
			t.Errorf("slugify(%q) = %q, want %q", in, got, want)
		}
	}
	if got := slugify("Μικρογραφία"); !strings.HasPrefix(got, "workflow-") {
		t.Errorf("greek name slug = %q", got)
	}
}

// TestImportUserMiniMaxWorkflow imports the user's real MiniMax workflow when
// it exists on this machine (read only, nothing is copied into the repo).
func TestImportUserMiniMaxWorkflow(t *testing.T) {
	const p = `E:\claude\youtube automation\config\comfy_workflows\minimax_h3_fl2v_api.json`
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Skip("user workflow not present")
	}
	svc, _ := newTestService(t, Config{}, nil)
	w, err := svc.SaveWorkflow("MiniMax H3 FL2V", "", "", raw)
	if err != nil {
		t.Fatal(err)
	}
	if w.Kind != "video" || !contains(w.Inputs, "image") || !contains(w.Inputs, "last_image") || !contains(w.Inputs, "prompt") || !contains(w.Inputs, "seed") {
		t.Errorf("imported = %+v", w)
	}
	// The UI-format sibling is rejected with a hint.
	if ui, err := os.ReadFile(strings.Replace(p, "_api.json", "_8gb.json", 1)); err == nil {
		if _, err := svc.SaveWorkflow("ui", "", "", ui); err == nil || !strings.Contains(err.Error(), "UI-format") {
			t.Errorf("UI workflow err = %v", err)
		}
	}
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
