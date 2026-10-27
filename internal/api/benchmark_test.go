package api_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"kleos/internal/model"
)

func TestVideoBenchmark(t *testing.T) {
	ts, svc := newServer(t)
	ctx := t.Context()
	cr := &model.Creator{ChannelID: "UCbench", Title: "Bench"}
	if err := svc.Store.SaveCreator(ctx, cr); err != nil {
		t.Fatal(err)
	}
	thumb := &model.ThumbMetrics{Width: 1280, Height: 720, AspectRatio: 16.0 / 9, CustomLikely: true, Brightness: 0.5, Contrast: 0.25,
		Colorfulness: 70, Saturation: 0.4, Sharpness: 0.7, Clutter: 0.6, MobileContrast: 0.8, SubjectFocus: 0.2,
		TextCoverage: 0.02, TextBoxes: []model.Box{{X: 0.1, Y: 0.1, W: 0.3, H: 0.05}}, TextHeight: 0.04, TextLines: 1,
		FaceCount: 1, FaceArea: 0.06, Faces: []model.Box{{X: 0.5, Y: 0.2, W: 0.18, H: 0.33}}}
	vids := []model.Video{
		{ID: "vidbench001", CreatorID: cr.ID, ChannelID: cr.ChannelID, Title: "With thumb", Thumb: thumb},
		{ID: "vidbench002", CreatorID: cr.ID, ChannelID: cr.ChannelID, Title: "No thumb"},
	}
	if err := svc.Store.SaveVideos(ctx, vids); err != nil {
		t.Fatal(err)
	}
	type pos struct {
		Group      string  `json:"group"`
		Percentile float64 `json:"percentile"`
		P50        float64 `json:"p50"`
	}
	type resp struct {
		VideoID  string `json:"videoId"`
		Analyzed bool   `json:"analyzed"`
		Source   string `json:"source"`
		Groups   []struct {
			ID     string `json:"id"`
			Thumbs int    `json:"thumbs"`
		} `json:"groups"`
		Metrics []struct {
			Key     string  `json:"key"`
			Has     bool    `json:"has"`
			Value   float64 `json:"value"`
			Verdict string  `json:"verdict"`
			Groups  []pos   `json:"groups"`
		} `json:"metrics"`
	}
	code, body := call(t, ts.Client(), "GET", ts.URL+"/api/videos/vidbench001/benchmark", nil)
	if code != 200 {
		t.Fatalf("benchmark = %d %s", code, body)
	}
	var r resp
	if err := json.Unmarshal(body, &r); err != nil {
		t.Fatal(err)
	}
	if !r.Analyzed || r.Source != "default" || len(r.Groups) != 2 || r.Groups[0].ID != "global_top" || r.Groups[0].Thumbs < 100 {
		t.Fatalf("header %+v", r)
	}
	byKey := map[string]int{}
	for i, m := range r.Metrics {
		byKey[m.Key] = i
	}
	th := r.Metrics[byKey["textHeight"]]
	if !th.Has || th.Value != 0.04 || len(th.Groups) != 2 || th.Groups[0].Percentile > 10 || th.Verdict != "poor" {
		t.Errorf("tiny text must sit at the bottom of the benchmark: %+v", th)
	}
	if fa := r.Metrics[byKey["faceArea"]]; !fa.Has || fa.Groups[0].Percentile < 35 || fa.Groups[0].Percentile > 65 {
		t.Errorf("median face: %+v", fa)
	}

	code, body = call(t, ts.Client(), "GET", ts.URL+"/api/videos/vidbench002/benchmark", nil)
	if code != 200 {
		t.Fatalf("no thumb = %d %s", code, body)
	}
	r = resp{}
	_ = json.Unmarshal(body, &r)
	if r.Analyzed || len(r.Metrics) == 0 || r.Metrics[0].Has {
		t.Errorf("video without thumbnail: %+v", r)
	}
	if code, _ := call(t, ts.Client(), "GET", ts.URL+"/api/videos/nope/benchmark", nil); code != 404 {
		t.Errorf("unknown video = %d", code)
	}
	var many []string
	for i := 0; i < 61; i++ {
		many = append(many, fmt.Sprintf("@c%d", i))
	}
	code, body = call(t, ts.Client(), "POST", ts.URL+"/api/benchmark/rebuild", map[string]any{"groups": []map[string]any{{"id": "x", "channels": many}}})
	if code != 400 {
		t.Errorf("too many channels = %d %s", code, body)
	}
}
