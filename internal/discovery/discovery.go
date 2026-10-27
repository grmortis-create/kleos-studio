// Package discovery is the Greek Radar: it finds Greek YouTube channels,
// quick-audits them and ranks them as leads by optimization opportunity.
package discovery

import (
	"context"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"kleos/internal/audit"
	"kleos/internal/jobs"
	"kleos/internal/model"
	"kleos/internal/scoring"
	"kleos/internal/store"
	"kleos/internal/youtube"
)

// Service runs discovery. Safe for concurrent use.
type Service struct {
	st    *store.Store
	audit *audit.Service
	hub   *jobs.Hub
}

// New creates the service.
func New(st *store.Store, a *audit.Service, hub *jobs.Hub) *Service {
	return &Service{st: st, audit: a, hub: hub}
}

// Defaults fills missing parameters.
func Defaults(p *model.DiscoveryParams) {
	if p.MaxChannels <= 0 {
		p.MaxChannels = 25
	}
	if p.MaxChannels > 200 {
		p.MaxChannels = 200
	}
	if p.VideosPerChannel <= 0 {
		p.VideosPerChannel = 8
	}
	if p.VideosPerChannel > 30 {
		p.VideosPerChannel = 30
	}
	if p.MinGreekRatio <= 0 {
		p.MinGreekRatio = 0.35
	}
	if p.Content = model.NormalizeContent(p.Content); p.Content == "" {
		p.Content = model.ContentBoth
	}
}

// Queries expands niches and keywords into search queries (deduplicated).
func Queries(p model.DiscoveryParams) []string {
	seen := map[string]bool{}
	var out []string
	add := func(q string) {
		q = strings.TrimSpace(q)
		k := strings.ToLower(q)
		if q == "" || seen[k] {
			return
		}
		seen[k] = true
		out = append(out, q)
	}
	for _, k := range p.Keywords {
		add(k)
	}
	for _, id := range p.Niches {
		if n, ok := NicheByID(id); ok {
			for _, k := range n.Keywords {
				add(k)
			}
		}
	}
	return out
}

type candidate struct {
	hit   youtube.ChannelHit
	niche string
}

// Run executes a discovery run and updates it as it goes.
func (s *Service) Run(ctx context.Context, run *model.DiscoveryRun, ctl *jobs.Ctl) error {
	p := run.Params
	Defaults(&p)
	run.Params = p
	run.Status = model.JobRunning
	_ = s.st.SaveDiscoveryRun(ctx, run)
	yt := s.audit.YouTube()

	queries := Queries(p)
	if len(queries) == 0 && !p.IncludeTrending {
		return fmt.Errorf("choose at least one niche or keyword")
	}
	nicheOf := map[string]string{}
	for _, id := range p.Niches {
		if n, ok := NicheByID(id); ok {
			for _, k := range n.Keywords {
				nicheOf[strings.ToLower(k)] = id
			}
		}
	}

	// 1. Collect candidates.
	known, _ := s.st.ChannelIDs(ctx)
	seen := map[string]bool{}
	var cands []candidate
	total := len(queries)
	if p.IncludeTrending {
		total++
		ctl.Progress(0.01, "Scanning the Greek trending charts")
		hits, err := yt.TrendingChannels(ctx, 50)
		if err != nil {
			log.Printf("discovery: trending: %v", err)
		}
		for _, h := range hits {
			if !seen[h.ChannelID] {
				seen[h.ChannelID] = true
				cands = append(cands, candidate{hit: h})
			}
		}
	}
	for i, q := range queries {
		if err := ctx.Err(); err != nil {
			return err
		}
		ctl.Progress(0.02+0.23*float64(i)/float64(max(1, total)), fmt.Sprintf("Searching “%s”", q))
		hits, err := yt.SearchChannels(ctx, q, 20)
		if err != nil {
			log.Printf("discovery: search %q: %v", q, err)
			continue
		}
		for _, h := range hits {
			if h.ChannelID == "" || seen[h.ChannelID] {
				continue
			}
			seen[h.ChannelID] = true
			cands = append(cands, candidate{hit: h, niche: nicheOf[strings.ToLower(q)]})
		}
	}
	run.Scanned = len(cands)

	// 2. Pre-filter on search data.
	var queue []candidate
	for _, c := range cands {
		h := c.hit
		if p.MinSubs > 0 && h.Subscribers > 0 && h.Subscribers < p.MinSubs {
			continue
		}
		if p.MaxSubs > 0 && h.Subscribers > p.MaxSubs {
			continue
		}
		text := h.Title + " " + h.Description
		if strings.TrimSpace(h.Description) != "" && scoring.GreekRatio(text) == 0 && !hasGreekHint(text) {
			continue // clearly not Greek
		}
		queue = append(queue, c)
	}
	ctl.Progress(0.26, fmt.Sprintf("Found %d channels - auditing", len(queue)))

	// 3. Quick audit in parallel.
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 3)
	processed := 0
	for _, c := range queue {
		mu.Lock()
		enough := run.Found >= p.MaxChannels
		mu.Unlock()
		if enough || ctx.Err() != nil {
			break
		}
		wg.Add(1)
		go func(c candidate) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-sem }()
			mu.Lock()
			if run.Found >= p.MaxChannels {
				mu.Unlock()
				return
			}
			mu.Unlock()

			id, ok := s.evaluate(ctx, c, p, known)
			mu.Lock()
			processed++
			if ok && run.Found >= p.MaxChannels {
				// Another worker filled the last slot: keep the creator in the
				// database (it is audited) but do not count it in this run.
				ok = false
			}
			if ok {
				run.Found++
				run.Audited++
				run.CreatorIDs = append(run.CreatorIDs, id)
			}
			done := run.Found
			pr := processed
			mu.Unlock()
			ctl.Progress(0.26+0.72*float64(min(done, p.MaxChannels))/float64(p.MaxChannels),
				fmt.Sprintf("Audited %d channels, %d leads", pr, done))
			if ok {
				_ = s.st.SaveDiscoveryRun(context.Background(), run)
				s.hub.Publish(jobs.Event{Type: "lead", Data: map[string]any{"id": id, "runId": run.ID}})
			}
		}(c)
	}
	wg.Wait()
	now := time.Now().UTC()
	run.FinishedAt = &now
	run.Status = model.JobDone
	if ctx.Err() != nil {
		run.Status = model.JobCanceled
	}
	return s.st.SaveDiscoveryRun(context.Background(), run)
}

func hasGreekHint(s string) bool {
	l := strings.ToLower(s)
	for _, w := range []string{"greek", "greece", "ellada", "elliniko", "ellinika", "athens", "athina", "thessaloniki", "gr"} {
		if strings.Contains(l, w) {
			return true
		}
	}
	return false
}

// evaluate audits one candidate. It returns the creator id and whether it is a lead.
func (s *Service) evaluate(ctx context.Context, c candidate, p model.DiscoveryParams, known map[string]int64) (int64, bool) {
	if id, ok := known[c.hit.ChannelID]; ok {
		// Already in the database: count it as found without re-auditing.
		existing, err := s.st.GetCreator(ctx, id)
		if err != nil {
			return 0, false
		}
		return id, existing.GreekRatio >= p.MinGreekRatio || existing.Country == "GR"
	}
	cr, existed, err := s.audit.Resolve(ctx, c.hit.ChannelID, audit.AddOptions{Source: "discovery", Status: model.StatusLead, Category: c.niche})
	if err != nil {
		log.Printf("discovery: resolve %s: %v", c.hit.ChannelID, err)
		return 0, false
	}
	if existed {
		return cr.ID, true
	}
	if p.MinSubs > 0 && cr.Subscribers > 0 && cr.Subscribers < p.MinSubs || p.MaxSubs > 0 && cr.Subscribers > p.MaxSubs {
		_ = s.st.DeleteCreator(ctx, cr.ID)
		return 0, false
	}
	checkLinks := true
	audited, err := s.audit.AuditCreator(ctx, cr.ID, audit.Options{MaxVideos: p.VideosPerChannel, Content: p.Content, CheckLinks: &checkLinks, SkipChannel: true, SkipComments: true}, nil)
	if err != nil {
		log.Printf("discovery: audit %s: %v", cr.Title, err)
		_ = s.st.DeleteCreator(ctx, cr.ID)
		return 0, false
	}
	greek := audited.GreekRatio >= p.MinGreekRatio || (audited.Country == "GR" && audited.GreekRatio >= p.MinGreekRatio/2)
	active := true
	if p.ActiveWithinDays > 0 {
		active = audited.LastUploadAt != nil && time.Since(*audited.LastUploadAt) <= time.Duration(p.ActiveWithinDays)*24*time.Hour
	}
	if !greek || !active || audited.Scores.VideosAnalyzed == 0 {
		_ = s.st.DeleteCreator(ctx, cr.ID)
		return 0, false
	}
	return audited.ID, true
}
