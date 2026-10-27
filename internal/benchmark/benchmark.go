// Package benchmark learns what top creators' thumbnails look like: it reads
// the newest long-form uploads of curated channels (keyless YouTube client),
// analyzes their thumbnails (internal/analysis) and stores percentile
// distributions of every thumbnail metric in the scoring.Benchmark format.
//
// The default benchmark embedded in the scoring package was built with this
// package (see DefaultGroups and docs/METHODOLOGY.md); POST
// /api/benchmark/rebuild rebuilds it and stores it in the settings table
// under SettingKey, and LoadStored applies a stored one at startup.
package benchmark

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"kleos/internal/analysis"
	"kleos/internal/model"
	"kleos/internal/scoring"
	"kleos/internal/store"
	"kleos/internal/youtube"
)

// SettingKey is the settings-table key of a rebuilt benchmark.
const SettingKey = "thumb_benchmark"

// Limits.
const (
	DefaultPerChannel  = 25
	MaxPerChannel      = 50
	MaxChannels        = 60
	channelConcurrency = 3
	thumbConcurrency   = 6
	minLongFormSec     = 61 // shorter uploads are Shorts-like
)

// Group is a named list of channels (handles, URLs or UC ids).
type Group struct {
	ID       string   `json:"id"`
	Label    string   `json:"label"`
	Channels []string `json:"channels"`
}

// DefaultGroups are the channels the embedded benchmark was built from
// (verified 2026-10-27): international packaging leaders and the biggest
// Greek creators that publish long-form videos with designed thumbnails.
func DefaultGroups() []Group {
	return []Group{
		{ID: scoring.BenchGlobal, Label: "Top creators", Channels: []string{
			"@MrBeast", "@MarkRober", "@mkbhd", "@veritasium", "@ryan", "@ColinandSamir",
			"@aliabdaal", "@YesTheory", "@dudeperfect", "@airrack", "@StokesTwins", "@Mrwhosetheboss",
		}},
		{ID: scoring.BenchGreek, Label: "Top Greek creators", Channels: []string{
			"@gl_show", "@Manos.Official", "@2JOfficial", "@akis_petretzikis", "@Unboxholics", "@2JGamesOfficial",
			"@PanosDentGames", "@ItsOnlySkillz", "@PanosDentOfficial", "@MrAntouon", "@HackyPixelz", "@TechItSerious",
		}},
	}
}

// Options control Build.
type Options struct {
	PerChannel int // newest long-form uploads per channel (default 25, max 50)
	// Progress reports 0-1 progress and a message (optional).
	Progress func(p float64, msg string)
	// OnThumb is called for every analysed thumbnail (optional, e.g. debug
	// sheets). It is called from several goroutines at once.
	OnThumb func(group, channel string, v *model.Video, m *model.ThumbMetrics)
}

// Builder builds benchmarks.
type Builder struct {
	YT     *youtube.Client
	Thumbs *analysis.ThumbAnalyzer
}

type channelResult struct {
	info   scoring.BenchChannel
	thumbs []*model.ThumbMetrics
}

// Build reads every channel of every group and computes the distributions.
// Channels that fail are listed with their error; the build fails only when
// a group ends up without any thumbnail or ctx is canceled.
func (b *Builder) Build(ctx context.Context, groups []Group, opts Options) (*scoring.Benchmark, error) {
	if b == nil || b.YT == nil || b.Thumbs == nil {
		return nil, errors.New("benchmark: builder needs a YouTube client and a thumbnail analyzer")
	}
	groups, err := cleanGroups(groups)
	if err != nil {
		return nil, err
	}
	per := opts.PerChannel
	if per <= 0 {
		per = DefaultPerChannel
	}
	per = min(per, MaxPerChannel)
	progress := opts.Progress
	if progress == nil {
		progress = func(float64, string) {}
	}

	type job struct {
		g, c int
	}
	var jobs []job
	results := make([][]channelResult, len(groups))
	for gi, g := range groups {
		results[gi] = make([]channelResult, len(g.Channels))
		for ci := range g.Channels {
			jobs = append(jobs, job{gi, ci})
		}
	}
	var (
		mu   sync.Mutex
		done int
		wg   sync.WaitGroup
	)
	sem := make(chan struct{}, channelConcurrency)
	progress(0.01, fmt.Sprintf("Reading %d channels", len(jobs)))
	for _, j := range jobs {
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			wg.Wait()
			return nil, ctx.Err()
		}
		wg.Add(1)
		go func(j job) {
			defer wg.Done()
			defer func() { <-sem }()
			g := groups[j.g]
			r := b.channel(ctx, g.ID, g.Channels[j.c], per, opts.OnThumb)
			mu.Lock()
			results[j.g][j.c] = r
			done++
			msg := fmt.Sprintf("%s: %d thumbnails", displayName(r.info), len(r.thumbs))
			if r.info.Error != "" {
				msg = fmt.Sprintf("%s: %s", displayName(r.info), r.info.Error)
			}
			p := 0.02 + 0.95*float64(done)/float64(len(jobs))
			mu.Unlock()
			progress(p, msg)
		}(j)
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	out := &scoring.Benchmark{Version: scoring.BenchmarkVersion, BuiltAt: time.Now().UTC(), PerChannel: per,
		Groups: map[string]*scoring.BenchGroup{}}
	for gi, g := range groups {
		bg := aggregate(g.Label, results[gi])
		if bg.Thumbs == 0 {
			return nil, fmt.Errorf("benchmark: group %q: no thumbnail could be analysed (%s)", g.ID, firstError(results[gi]))
		}
		out.Groups[g.ID] = bg
	}
	progress(1, "Benchmark built")
	return out, nil
}

// channel reads one channel and analyses its newest long-form thumbnails.
func (b *Builder) channel(ctx context.Context, group, input string, per int, onThumb func(string, string, *model.Video, *model.ThumbMetrics)) channelResult {
	r := channelResult{info: scoring.BenchChannel{Input: input}}
	id, err := b.YT.ResolveChannel(ctx, input)
	if err != nil {
		r.info.Error = "resolve: " + err.Error()
		return r
	}
	r.info.ChannelID = id
	if c, err := b.YT.GetChannel(ctx, id); err == nil && c != nil {
		r.info.Title, r.info.Subscribers = c.Title, c.Subscribers
	}
	vids, err := b.YT.ListVideos(ctx, id, youtube.ListOptions{Max: per + 6, SkipComments: true})
	if err != nil {
		r.info.Error = "list videos: " + err.Error()
		return r
	}
	var picked []model.Video
	for _, v := range vids {
		if v.IsShort || v.IsLive || (v.DurationSec > 0 && v.DurationSec < minLongFormSec) {
			continue
		}
		picked = append(picked, v)
		if len(picked) >= per {
			break
		}
	}
	thumbs := make([]*model.ThumbMetrics, len(picked))
	var wg sync.WaitGroup
	sem := make(chan struct{}, thumbConcurrency)
	for i := range picked {
		if ctx.Err() != nil {
			break
		}
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			continue
		}
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			defer func() { <-sem }()
			m, err := b.Thumbs.AnalyzeVideoFast(ctx, picked[i].ID)
			if err != nil {
				return
			}
			thumbs[i] = m
			if onThumb != nil {
				onThumb(group, displayName(r.info), &picked[i], m)
			}
		}(i)
	}
	wg.Wait()
	for _, m := range thumbs {
		if m != nil {
			r.thumbs = append(r.thumbs, m)
		}
	}
	if len(r.thumbs) == 0 && r.info.Error == "" {
		r.info.Error = fmt.Sprintf("no long-form thumbnail among %d uploads", len(vids))
	}
	return r
}

// aggregate computes a group's distributions from per-channel thumbnails.
// Channel stats (shares, medians) are filled in place.
func aggregate(label string, chans []channelResult) *scoring.BenchGroup {
	g := &scoring.BenchGroup{Label: label, Channels: []scoring.BenchChannel{}, Shares: map[string]float64{}, Metrics: map[string]scoring.BenchDist{}}
	values := map[string][]float64{}
	withText, withFace := 0, 0
	for i := range chans {
		c := &chans[i]
		var th, fa []float64
		ct, cf := 0, 0
		for _, m := range c.thumbs {
			for _, def := range scoring.BenchMetrics {
				if v, ok := def.Value(m); ok {
					values[def.Key] = append(values[def.Key], v)
				}
			}
			if scoring.HasText(m) {
				ct++
				th = append(th, scoring.TextHeightOf(m))
			}
			if m.FaceCount > 0 {
				cf++
				fa = append(fa, m.FaceArea)
			}
		}
		n := len(c.thumbs)
		c.info.Thumbs = n
		if n > 0 {
			c.info.TextShare = round3(float64(ct) / float64(n))
			c.info.FaceShare = round3(float64(cf) / float64(n))
			c.info.TextHeight = medianOf(th)
			c.info.FaceArea = medianOf(fa)
		}
		g.Thumbs += n
		withText += ct
		withFace += cf
		g.Channels = append(g.Channels, c.info)
	}
	if g.Thumbs > 0 {
		g.Shares[scoring.ShareWithText] = round3(float64(withText) / float64(g.Thumbs))
		g.Shares[scoring.ShareWithFace] = round3(float64(withFace) / float64(g.Thumbs))
	}
	for k, v := range values {
		g.Metrics[k] = scoring.NewBenchDist(v)
	}
	return g
}

// Merge returns base with the groups of upd replacing (or adding to) its
// groups; BuiltAt and PerChannel come from upd.
func Merge(base, upd *scoring.Benchmark) *scoring.Benchmark {
	if upd == nil {
		return base
	}
	out := &scoring.Benchmark{Version: scoring.BenchmarkVersion, BuiltAt: upd.BuiltAt, PerChannel: upd.PerChannel, Note: upd.Note,
		Groups: map[string]*scoring.BenchGroup{}}
	if base != nil {
		for id, g := range base.Groups {
			out.Groups[id] = g
		}
	}
	for id, g := range upd.Groups {
		out.Groups[id] = g
	}
	return out
}

// LoadStored applies the benchmark stored under SettingKey (if any) with
// scoring.SetBenchmark. It returns whether one was applied. Call it once at
// startup after the store is open.
func LoadStored(st *store.Store) (bool, error) {
	if st == nil {
		return false, nil
	}
	var b scoring.Benchmark
	found, err := st.GetSetting(SettingKey, &b)
	if err != nil {
		return false, fmt.Errorf("benchmark: load stored: %w", err)
	}
	if !found {
		return false, nil
	}
	if err := scoring.SetBenchmark(&b); err != nil {
		return false, fmt.Errorf("benchmark: stored benchmark rejected: %w", err)
	}
	return true, nil
}

// Save stores a benchmark under SettingKey and applies it.
func Save(st *store.Store, b *scoring.Benchmark) error {
	if err := b.Validate(); err != nil {
		return err
	}
	if st != nil {
		if err := st.PutSetting(SettingKey, b); err != nil {
			return fmt.Errorf("benchmark: store: %w", err)
		}
	}
	return scoring.SetBenchmark(b)
}

// cleanGroups trims, de-duplicates and validates the channel lists.
func cleanGroups(groups []Group) ([]Group, error) {
	if len(groups) == 0 {
		groups = DefaultGroups()
	}
	var out []Group
	total := 0
	for _, g := range groups {
		g.ID = strings.TrimSpace(g.ID)
		if g.ID == "" {
			return nil, errors.New("benchmark: group without id")
		}
		if g.Label == "" {
			g.Label = g.ID
		}
		seen := map[string]bool{}
		var chans []string
		for _, c := range g.Channels {
			c = strings.TrimSpace(c)
			if c == "" || seen[strings.ToLower(c)] {
				continue
			}
			seen[strings.ToLower(c)] = true
			chans = append(chans, c)
		}
		if len(chans) == 0 {
			return nil, fmt.Errorf("benchmark: group %q has no channels", g.ID)
		}
		g.Channels = chans
		total += len(chans)
		out = append(out, g)
	}
	if total > MaxChannels {
		return nil, fmt.Errorf("benchmark: %d channels, at most %d", total, MaxChannels)
	}
	return out, nil
}

func displayName(c scoring.BenchChannel) string {
	if c.Title != "" {
		return c.Title
	}
	return c.Input
}

func firstError(rs []channelResult) string {
	for _, r := range rs {
		if r.info.Error != "" {
			return displayName(r.info) + ": " + r.info.Error
		}
	}
	return "no channels"
}

func medianOf(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	n := len(s)
	if n%2 == 1 {
		return round3(s[n/2])
	}
	return round3((s[n/2-1] + s[n/2]) / 2)
}

func round3(x float64) float64 { return float64(int64(x*1000+0.5)) / 1000 }
