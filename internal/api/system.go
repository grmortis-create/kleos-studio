package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"kleos/internal/jobs"
	"kleos/internal/model"
	"kleos/internal/store"
)

// ---------------------------------------------------------------------------
// dashboard
// ---------------------------------------------------------------------------

type elementAvg struct {
	Title       float64 `json:"title"`
	Thumbnail   float64 `json:"thumbnail"`
	Description float64 `json:"description"`
	Tags        float64 `json:"tags"`
	Links       float64 `json:"links"`
	Channel     float64 `json:"channel"`
}

type issueRow struct {
	model.IssueAgg
	Creators int `json:"creators"`
}

type improver struct {
	Creator model.Creator `json:"creator"`
	From    float64       `json:"from"`
	To      float64       `json:"to"`
	Delta   float64       `json:"delta"`
}

func (s *Server) dashboard(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	tracked := true
	cs, err := s.Store.ListCreators(ctx, store.CreatorFilter{Tracked: &tracked})
	if err != nil {
		fail(w, err)
		return
	}
	notTracked := false
	leads, _ := s.Store.ListCreators(ctx, store.CreatorFilter{Tracked: &notTracked, Sort: "opportunity", Limit: 8})
	statusCounts, _ := s.Store.StatusCounts(ctx)
	vstats, _ := s.Store.CountVideos(ctx, true)
	_, leadCount, _ := s.Store.CountCreators(ctx)

	var avg elementAvg
	var overallSum float64
	n := 0
	dist := make([]int, 10)
	issues := map[string]*issueRow{}
	openIssues := 0
	for _, c := range cs {
		if c.Scores.VideosAnalyzed == 0 {
			continue
		}
		n++
		overallSum += c.Scores.Overall
		avg.Title += c.Scores.Title
		avg.Thumbnail += c.Scores.Thumbnail
		avg.Description += c.Scores.Description
		avg.Tags += c.Scores.Tags
		avg.Links += c.Scores.Links
		avg.Channel += c.Scores.Channel
		for i, d := range c.Scores.Distribution {
			if i < 10 {
				dist[i] += d
			}
		}
		openIssues += c.Scores.IssueCount
		for _, is := range c.Scores.TopIssues {
			row, ok := issues[is.CheckID]
			if !ok {
				row = &issueRow{IssueAgg: is}
				row.Count, row.Total = 0, 0
				issues[is.CheckID] = row
			}
			row.Count += is.Count
			row.Total += is.Total
			row.Creators++
		}
	}
	if n > 0 {
		f := float64(n)
		avg = elementAvg{avg.Title / f, avg.Thumbnail / f, avg.Description / f, avg.Tags / f, avg.Links / f, avg.Channel / f}
	}
	topIssues := make([]issueRow, 0, len(issues))
	for _, v := range issues {
		topIssues = append(topIssues, *v)
	}
	impactW := map[string]int{model.ImpactHigh: 3, model.ImpactMedium: 2, model.ImpactLow: 1}
	sort.Slice(topIssues, func(i, j int) bool {
		a, b := topIssues[i], topIssues[j]
		return a.Count*impactW[a.Impact] > b.Count*impactW[b.Impact]
	})
	if len(topIssues) > 8 {
		topIssues = topIssues[:8]
	}

	// needs attention: lowest scores first
	attention := make([]model.Creator, 0)
	for _, c := range cs {
		if c.Scores.VideosAnalyzed > 0 {
			attention = append(attention, summarize(c))
		}
	}
	sort.Slice(attention, func(i, j int) bool { return attention[i].Scores.Overall < attention[j].Scores.Overall })
	if len(attention) > 6 {
		attention = attention[:6]
	}

	// improvements over 30 days
	since := time.Now().AddDate(0, 0, -30)
	var improvers []improver
	for _, c := range cs {
		sn, err := s.Store.Snapshots(ctx, c.ID, since)
		if err != nil || len(sn) < 2 {
			continue
		}
		first, last := sn[0].Overall, sn[len(sn)-1].Overall
		if first > 0 && last-first > 0.05 {
			improvers = append(improvers, improver{Creator: summarize(c), From: first, To: last, Delta: last - first})
		}
	}
	sort.Slice(improvers, func(i, j int) bool { return improvers[i].Delta > improvers[j].Delta })
	if len(improvers) > 5 {
		improvers = improvers[:5]
	}
	if improvers == nil {
		improvers = []improver{}
	}

	trend, _ := s.Store.PortfolioTrend(ctx, time.Now().AddDate(0, 0, -90))
	_, usageDays, _, _ := s.Store.UsageSummary(ctx, time.Now().AddDate(0, 0, -30))
	var aiCalls int
	var aiCost float64
	for _, d := range usageDays {
		aiCalls += d.Calls
		aiCost += d.CostUSD
	}
	applied, _ := s.Store.ListSuggestions(ctx, store.SuggestionFilter{Status: model.SugApplied, Limit: 1000})
	recentApplied := 0
	for _, sg := range applied {
		if sg.CreatedAt.After(since) {
			recentApplied++
		}
	}
	drafts, _ := s.Store.ListSuggestions(ctx, store.SuggestionFilter{Status: model.SugDraft, Limit: 1000})
	activity, _ := s.Store.ListActivity(ctx, 0, 14)
	avgOverall := 0.0
	if n > 0 {
		avgOverall = overallSum / float64(n)
	}
	delta := 0.0
	if len(trend) >= 2 {
		delta = trend[len(trend)-1].Value - trend[0].Value
	}
	ok(w, map[string]any{
		"kpis": map[string]any{
			"tracked": len(cs), "audited": n, "leads": leadCount, "clients": statusCounts[model.StatusClient],
			"videosAnalyzed": vstats.Videos, "avgScore": avgOverall, "avgScoreDelta": delta, "openIssues": openIssues,
			"aiCalls30d": aiCalls, "aiCost30d": aiCost, "applied30d": recentApplied, "pendingSuggestions": len(drafts),
		},
		"elements":         avg,
		"distribution":     dist,
		"trend":            trend,
		"topIssues":        topIssues,
		"needsAttention":   attention,
		"topOpportunities": summarizeAll(leads),
		"improvers":        improvers,
		"pipeline":         statusCounts,
		"activity":         activity,
		"aiUsage":          usageDays,
	})
}

func (s *Server) listActivity(w http.ResponseWriter, r *http.Request) {
	var cid int64
	fmt.Sscan(r.URL.Query().Get("creatorId"), &cid)
	a, err := s.Store.ListActivity(r.Context(), cid, queryInt(r, "limit", 50))
	if err != nil {
		fail(w, err)
		return
	}
	ok(w, a)
}

// search powers the command palette.
func (s *Server) search(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		ok(w, map[string]any{"creators": []model.Creator{}, "videos": []any{}})
		return
	}
	cs, err := s.Store.ListCreators(r.Context(), store.CreatorFilter{Query: q, Limit: 8})
	if err != nil {
		fail(w, err)
		return
	}
	vids, err := s.Store.SearchVideos(r.Context(), q, 10)
	if err != nil {
		fail(w, err)
		return
	}
	ok(w, map[string]any{"creators": summarizeAll(cs), "videos": vids})
}

// ---------------------------------------------------------------------------
// jobs & events
// ---------------------------------------------------------------------------

func (s *Server) listJobs(w http.ResponseWriter, r *http.Request) {
	active := s.Jobs.Active()
	recent, err := s.Store.ListJobs(r.Context(), queryInt(r, "limit", 40))
	if err != nil {
		fail(w, err)
		return
	}
	seen := map[string]bool{}
	out := make([]model.Job, 0, len(active)+len(recent))
	for _, j := range active {
		seen[j.ID] = true
		out = append(out, j)
	}
	for _, j := range recent {
		if !seen[j.ID] {
			out = append(out, j)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	ok(w, out)
}

func (s *Server) getJob(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if j, found := s.Jobs.Get(id); found {
		ok(w, j)
		return
	}
	j, err := s.Store.GetJob(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	ok(w, j)
}

func (s *Server) cancelJob(w http.ResponseWriter, r *http.Request) {
	ok(w, map[string]any{"canceled": s.Jobs.Cancel(r.PathValue("id"))})
}

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	fl, okf := w.(http.Flusher)
	if !okf {
		if u, ok2 := w.(interface{ Unwrap() http.ResponseWriter }); ok2 {
			fl, okf = u.Unwrap().(http.Flusher)
		}
	}
	if !okf {
		writeErr(w, http.StatusInternalServerError, "streaming not supported")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	ch, cancel := s.Hub.Subscribe()
	defer cancel()
	write := func(ev jobs.Event) bool {
		b, err := json.Marshal(ev.Data)
		if err != nil {
			return true
		}
		if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev.Type, b); err != nil {
			return false
		}
		fl.Flush()
		return true
	}
	write(jobs.Event{Type: "hello", Data: map[string]any{"version": s.Version}})
	ping := time.NewTicker(20 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case ev, open := <-ch:
			if !open || !write(ev) {
				return
			}
		case <-ping.C:
			if !write(jobs.Event{Type: "ping", Data: time.Now().Unix()}) {
				return
			}
		}
	}
}

// ---------------------------------------------------------------------------
// settings & system
// ---------------------------------------------------------------------------

func (s *Server) getSettings(w http.ResponseWriter, r *http.Request) { ok(w, s.Settings.Public()) }

func (s *Server) putSettings(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		fail(w, err)
		return
	}
	if _, err := s.Settings.Update(body); err != nil {
		fail(w, err)
		return
	}
	s.activity(r, "settings.updated", "Updated studio settings", 0, "")
	ok(w, s.Settings.Public())
}

func dirSize(root string) int64 {
	var total int64
	_ = filepath.WalkDir(root, func(_ string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if info, err := d.Info(); err == nil {
				total += info.Size()
			}
		}
		return nil
	})
	return total
}

func (s *Server) system(w http.ResponseWriter, r *http.Request) {
	n, _ := s.Store.CountUsers(r.Context())
	mode := "open"
	if n > 0 {
		mode = "team"
	}
	yt := s.Audit.YouTube()
	ok(w, map[string]any{
		"version": s.Version, "go": runtime.Version(), "os": runtime.GOOS + "/" + runtime.GOARCH,
		"dataDir": s.DataDir, "dbPath": s.Store.Path(), "dbSize": s.Store.Size(), "mediaSize": dirSize(s.MediaDir),
		"startedAt": s.StartedAt, "uptimeSec": int(time.Since(s.StartedAt).Seconds()), "mode": mode, "users": n,
		"baseUrl": s.BaseURL, "youtube": map[string]any{"mode": yt.Mode(), "usage": yt.Usage()},
		"activeJobs": len(s.Jobs.Active()),
	})
}

func (s *Server) backup(w http.ResponseWriter, r *http.Request) {
	tmp := filepath.Join(os.TempDir(), fmt.Sprintf("kleos-backup-%d.db", time.Now().UnixNano()))
	defer os.Remove(tmp)
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	if err := s.Store.Backup(ctx, tmp); err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="viewforge-backup-%s.db"`, time.Now().Format("2006-01-02")))
	http.ServeFile(w, r, tmp)
}

// integrations returns copy-paste snippets that let AI tools connect to the studio.
func (s *Server) integrations(w http.ResponseWriter, r *http.Request) {
	exe := s.Exe
	if exe == "" {
		exe = "kleos"
	}
	exeJSON, _ := json.Marshal(exe)
	base := s.BaseURL
	n, _ := s.Store.CountUsers(r.Context())
	tokenNote := "No token is needed while the studio has no user accounts."
	tokenArg := ""
	if n > 0 {
		tokenNote = "Create an API token in Settings → Team & API and replace <TOKEN>."
		tokenArg = " --token <TOKEN>"
	}
	args := []string{"mcp", "--url", base}
	if n > 0 {
		args = append(args, "--token", "<TOKEN>")
	}
	argsJSON, _ := json.Marshal(args)
	claudeDesktop := fmt.Sprintf(`{
  "mcpServers": {
    "kleos-studio": {
      "command": %s,
      "args": %s
    }
  }
}`, exeJSON, argsJSON)
	codexToml := fmt.Sprintf("[mcp_servers.kleos-studio]\ncommand = %s\nargs = %s\n", exeJSON, argsJSON)
	ok(w, map[string]any{
		"baseUrl":   base,
		"tokenNote": tokenNote,
		"mcp": map[string]any{
			"command":       fmt.Sprintf(`%q mcp --url %s%s`, exe, base, tokenArg),
			"claudeCode":    fmt.Sprintf(`claude mcp add kleos-studio -- %q mcp --url %s%s`, exe, base, tokenArg),
			"codex":         codexToml,
			"codexPath":     "~/.codex/config.toml",
			"claudeDesktop": claudeDesktop,
			"gemini":        claudeDesktop,
			"geminiPath":    "~/.gemini/settings.json",
		},
		"rest": map[string]any{
			"example": fmt.Sprintf(`curl -s %s/api/creators?tracked=1%s`, base, map[bool]string{true: ` -H "Authorization: Bearer <TOKEN>"`, false: ""}[n > 0]),
		},
	})
}

// ---------------------------------------------------------------------------
// updates
// ---------------------------------------------------------------------------

func (s *Server) updateRepo() string {
	if s.UpdateRepo != nil {
		return s.UpdateRepo()
	}
	return s.Settings.Get().UpdateRepo
}

// checkUpdate asks GitHub for the latest release (?cached=1 returns the last check).
func (s *Server) checkUpdate(w http.ResponseWriter, r *http.Request) {
	if s.Updater == nil {
		writeErr(w, http.StatusNotImplemented, "updates are not available in this build")
		return
	}
	if r.URL.Query().Get("cached") == "1" {
		if last := s.Updater.Last(); !last.CheckedAt.IsZero() {
			ok(w, last)
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	ok(w, s.Updater.Check(ctx, s.updateRepo(), s.Settings.Get().GitHubToken))
}

// installUpdate downloads the latest release, backs up the database and
// restarts the studio into the new version.
func (s *Server) installUpdate(w http.ResponseWriter, r *http.Request) {
	if s.Updater == nil || s.Restart == nil {
		writeErr(w, http.StatusNotImplemented, "updates are not available in this build")
		return
	}
	if n := len(s.Jobs.Active()); n > 0 {
		writeErr(w, http.StatusConflict, "%d job(s) are still running - wait until they finish", n)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Minute)
	defer cancel()
	info := s.Updater.Check(ctx, s.updateRepo(), s.Settings.Get().GitHubToken)
	if info.Error != "" || !info.Available {
		writeErr(w, http.StatusBadRequest, "%s", firstNonEmpty(info.Error, "you already run the latest version"))
		return
	}
	backup := filepath.Join(s.DataDir, "backups", "before-"+info.Latest+".db")
	_ = os.MkdirAll(filepath.Dir(backup), 0o755)
	if err := s.Store.Backup(ctx, backup); err != nil {
		writeErr(w, http.StatusInternalServerError, "backup before the update failed: %v", err)
		return
	}
	v, err := s.Updater.Install(ctx, s.updateRepo(), s.Settings.Get().GitHubToken)
	if err != nil {
		fail(w, err)
		return
	}
	s.activity(r, "system.update", "Updated ViewForge to "+v, 0, "")
	ok(w, map[string]any{"installed": v, "restarting": true})
	go func() {
		time.Sleep(700 * time.Millisecond) // let the response reach the browser
		s.Restart()
	}()
}
