package api

import (
	"context"
	"net/http"
	"time"

	"kleos/internal/benchmark"
	"kleos/internal/jobs"
	"kleos/internal/model"
	"kleos/internal/scoring"
	"kleos/internal/youtube"
)

// benchmarkResp is the comparison of a video's thumbnail with the
// top-creator benchmark (GET /api/videos/{id}/benchmark).
type benchmarkResp struct {
	VideoID  string `json:"videoId"`
	Analyzed bool   `json:"analyzed"` // the thumbnail has metrics
	Source   string `json:"source"`   // default (embedded) | rebuilt
	scoring.BenchReport
}

// videoBenchmark compares a video's thumbnail metrics with the current
// benchmark: per metric the value, its percentile in every group and the
// group's p10/p25/p50/p75/p90.
func (s *Server) videoBenchmark(w http.ResponseWriter, r *http.Request) {
	v, err := s.Store.GetVideo(r.Context(), r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	b := scoring.CurrentBenchmark()
	src := "rebuilt"
	if b == scoring.DefaultBenchmark() {
		src = "default"
	}
	ok(w, benchmarkResp{VideoID: v.ID, Analyzed: v.Thumb != nil, Source: src, BenchReport: b.Compare(v.Thumb)})
}

// rebuildBenchmarkReq is the body of POST /api/benchmark/rebuild. Empty
// groups rebuild the default channel lists. With Merge (default true)
// groups that are not rebuilt are kept from the current benchmark.
type rebuildBenchmarkReq struct {
	Groups     []benchmark.Group `json:"groups"`
	PerChannel int               `json:"perChannel"`
	Merge      *bool             `json:"merge"`
}

// rebuildBenchmark reads the channels' newest long-form thumbnails in a
// background job, stores the result (settings key thumb_benchmark) and
// applies it to scoring. Stored scores change on the next audit / rescore.
func (s *Server) rebuildBenchmark(w http.ResponseWriter, r *http.Request) {
	var in rebuildBenchmarkReq
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	groups := in.Groups
	if len(groups) == 0 {
		groups = benchmark.DefaultGroups()
	}
	n := 0
	for _, g := range groups {
		n += len(g.Channels)
	}
	if n == 0 || n > benchmark.MaxChannels {
		writeErr(w, http.StatusBadRequest, "give 1-%d channels", benchmark.MaxChannels)
		return
	}
	merge := in.Merge == nil || *in.Merge
	thumbs := s.Audit.Thumbs()
	hc := s.HTTP
	job := s.Jobs.Start("benchmark", "Rebuild thumbnail benchmark", model.Job{CreatedBy: userName(r)},
		func(ctx context.Context, ctl *jobs.Ctl) (any, error) {
			ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
			defer cancel()
			bl := &benchmark.Builder{
				YT:     youtube.New(youtube.Config{Mode: "keyless", Region: "GR", Lang: "en", HTTP: hc}),
				Thumbs: thumbs,
			}
			built, err := bl.Build(ctx, groups, benchmark.Options{PerChannel: in.PerChannel, Progress: ctl.Progress})
			if err != nil {
				return nil, err
			}
			out := built
			if merge {
				out = benchmark.Merge(scoring.CurrentBenchmark(), built)
			}
			if err := benchmark.Save(s.Store, out); err != nil {
				return nil, err
			}
			type groupSum struct {
				Label    string   `json:"label"`
				Thumbs   int      `json:"thumbs"`
				Channels int      `json:"channels"`
				Failed   []string `json:"failed"`
			}
			sum := map[string]groupSum{}
			for id, g := range built.Groups {
				gs := groupSum{Label: g.Label, Thumbs: g.Thumbs, Failed: []string{}}
				for _, c := range g.Channels {
					if c.Thumbs > 0 {
						gs.Channels++
					} else {
						gs.Failed = append(gs.Failed, c.Input+": "+c.Error)
					}
				}
				sum[id] = gs
			}
			return map[string]any{"builtAt": built.BuiltAt, "groups": sum, "note": "Re-score creators to apply the new benchmark to stored scores."}, nil
		})
	ok(w, job)
}
