// Package app wires all services together and runs the HTTP server.
package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"kleos/internal/ai"
	"kleos/internal/analysis"
	"kleos/internal/api"
	"kleos/internal/audit"
	"kleos/internal/benchmark"
	"kleos/internal/clipengine"
	"kleos/internal/creative"
	"kleos/internal/discovery"
	"kleos/internal/insights"
	"kleos/internal/jobs"
	"kleos/internal/model"
	"kleos/internal/review"
	"kleos/internal/scoring"
	"kleos/internal/settings"
	"kleos/internal/store"
	"kleos/internal/update"
)

// Config is the runtime configuration.
type Config struct {
	DataDir     string
	Host        string
	Port        int
	OpenBrowser bool
	Version     string
	Web         fs.FS  // embedded UI (may be nil)
	UpdateRepo  string // default GitHub repository for updates (set at build time)
}

// DefaultDataDir picks where the database lives: $KLEOS_DATA, else a "data"
// folder next to the executable (portable), else the user config dir.
func DefaultDataDir() string {
	if d := os.Getenv("KLEOS_DATA"); d != "" {
		return d
	}
	exe, err := os.Executable()
	if err == nil {
		dir := filepath.Dir(exe)
		lower := strings.ToLower(dir)
		if strings.Contains(lower, "go-build") || strings.Contains(lower, filepath.Join("appdata", "local", "temp")) {
			if wd, err := os.Getwd(); err == nil {
				return filepath.Join(wd, "data")
			}
		}
		candidate := filepath.Join(dir, "data")
		if writable(dir) {
			return candidate
		}
	}
	if cfg, err := os.UserConfigDir(); err == nil {
		return filepath.Join(cfg, "KleosStudio")
	}
	return "data"
}

func writable(dir string) bool {
	f, err := os.CreateTemp(dir, ".kleos-write-test-*")
	if err != nil {
		return false
	}
	name := f.Name()
	f.Close()
	os.Remove(name)
	return true
}

// Services are the wired services (also used by CLI subcommands).
type Services struct {
	Store    *store.Store
	Settings *settings.Manager
	Hub      *jobs.Hub
	Jobs     *jobs.Manager
	Audit    *audit.Service
	Disc     *discovery.Service
	AI       *ai.Manager
	Creative *creative.Service
	Links    *analysis.LinkChecker
	HTTP     *http.Client
	MediaDir string
	// ClipEngine is the built-in clip engine (Python, managed by the studio).
	ClipEngine *clipengine.Manager
}

// ClipSource is the source of the built-in clip engine (app/, VERSION,
// requirements.lock). The program sets it from the embedded files; nil in tests.
var ClipSource fs.FS

// Open opens the database and wires the services.
func Open(dataDir string) (*Services, error) {
	st, err := store.Open(dataDir)
	if err != nil {
		return nil, err
	}
	set, err := settings.Load(st)
	if err != nil {
		st.Close()
		return nil, err
	}
	// A benchmark rebuilt from the UI (Settings) replaces the built-in one.
	if _, err := benchmark.LoadStored(st); err != nil {
		log.Printf("thumbnail benchmark: %v", err)
	}
	mediaDir := filepath.Join(dataDir, "media")
	_ = os.MkdirAll(filepath.Join(mediaDir, "generated"), 0o755)
	workflows := filepath.Join(dataDir, "comfy", "workflows")
	_ = os.MkdirAll(workflows, 0o755)

	httpClient := &http.Client{Timeout: 90 * time.Second}
	hub := jobs.NewHub()
	jm := jobs.NewManager(hub, st, map[string]int{
		"audit": 2, "discovery": 1, "ai": 4, "thumbgen": 2, "comfy": 1, "clips": 3, "links": 2, "refresh": 3, "brief": 2, "review": 2, "benchmark": 1,
		"clipengine": 1, "analytics": 2, "social": 2,
	})
	thumbs := analysis.NewThumbAnalyzer(httpClient, filepath.Join(dataDir, "cache", "thumbs"))
	links := analysis.NewLinkChecker(httpClient)
	au := audit.New(st, set, thumbs, links, hub, httpClient)
	disc := discovery.New(st, au, hub)
	aim := ai.NewManager(st)

	providerCfg := func(id string) model.AIProviderConfig {
		all, _ := st.LoadProviderConfigs()
		cfg, stored := all[id]
		if !stored {
			cfg = model.AIProviderConfig{ID: id, Enabled: true} // new installs: everything on, status shows what is missing
		}
		if cfg.APIKey == "" {
			base := map[string]string{"openai-image": "openai", "gemini-image": "gemini"}[id]
			if base != "" {
				b := st.ProviderConfig(base)
				cfg.APIKey = b.APIKey
				if cfg.BaseURL == "" && base == "openai" {
					cfg.BaseURL = b.BaseURL
				}
			}
		}
		return cfg
	}
	recordUsage := func(ev model.AIUsageEvent) {
		if err := st.RecordUsage(ev); err != nil {
			log.Printf("record usage: %v", err)
		}
	}
	// Built-in clip engine: the source ships in this program (ClipSource).
	ce := clipengine.New(filepath.Join(dataDir, "clipengine"), ClipSource, &http.Client{})
	creativeCfg := func(s settings.Settings) creative.Config {
		return creative.Config{MediaDir: mediaDir, WorkflowsDir: workflows, ComfyURL: s.ComfyURL, ClipsURL: s.ClipsURL,
			ClipsMode: s.ClipsMode, Builtin: ce,
			AssetStudioURL: s.AssetStudioURL, HTTP: httpClient, ProviderConfig: providerCfg, RecordUsage: recordUsage,
			CodexState: func() creative.CodexState { return creative.CodexState(aim.CodexImageState()) }, CodexImages: aim.CodexImages}
	}
	// AI vision review of thumbnails during audits (opt-in in settings).
	scoring.ReviewShare = set.Get().ThumbReviewShare
	set.OnChange(func(s settings.Settings) { scoring.ReviewShare = s.ThumbReviewShare })
	au.ReviewHook = func(ctx context.Context, c *model.Creator, videos []model.Video, progress func(done, total int)) {
		cur := set.Get()
		if !cur.ThumbReviewAuto || !c.Tracked {
			return
		}
		target, err := review.PickTarget(ctx, aim, cur.ThumbReviewTarget)
		if err != nil {
			return
		}
		_, _, err = review.Batch(ctx, aim, target, c, videos, false, 30, thumbs.CachedImage, "Audit", progress)
		if err != nil {
			log.Printf("thumbnail review of %s: %v", c.Title, err)
		}
	}

	cr := creative.New(creativeCfg(set.Get()))
	set.OnChange(func(s settings.Settings) { cr.SetConfig(creativeCfg(s)) })

	return &Services{Store: st, Settings: set, Hub: hub, Jobs: jm, Audit: au, Disc: disc, AI: aim, Creative: cr,
		Links: links, HTTP: httpClient, MediaDir: mediaDir, ClipEngine: ce}, nil
}

func isLoopbackHost(h string) bool {
	if h == "" || h == "localhost" {
		return h == "localhost"
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// Run starts the studio and blocks until ctx is canceled.
func Run(ctx context.Context, cfg Config) error {
	if cfg.DataDir == "" {
		cfg.DataDir = DefaultDataDir()
	}
	if cfg.Host == "" {
		cfg.Host = "127.0.0.1"
	}
	if cfg.Port == 0 {
		cfg.Port = 7654
	}
	closeLog := openLogFile(cfg.DataDir)
	defer closeLog()
	svc, err := Open(cfg.DataDir)
	if err != nil {
		return err
	}
	defer svc.Store.Close()
	pidFile := filepath.Join(filepath.Dir(svc.Store.Path()), "kleos.pid")
	if os.Getenv("KLEOS_RESTART") != "1" {
		if url := runningInstance(pidFile); url != "" {
			log.Printf("ViewForge already runs with this data folder: %s - opening it", url)
			if cfg.OpenBrowser {
				openBrowser(url)
			}
			return nil
		}
	}
	update.CleanupOld()
	previous := noteVersion(filepath.Dir(svc.Store.Path()), cfg.Version)
	if previous != "" {
		log.Printf("updated from %s to %s", previous, cfg.Version)
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	upd := update.New(cfg.Version)
	repoOf := func() string {
		if r := svc.Settings.Get().UpdateRepo; r != "" {
			return r
		}
		return cfg.UpdateRepo
	}
	restart := func() {
		exe, err := os.Executable()
		if err != nil {
			log.Printf("restart: %v", err)
			return
		}
		cmd := exec.Command(exe, os.Args[1:]...)
		cmd.Env = append(os.Environ(), "KLEOS_RESTART=1", "KLEOS_NO_BROWSER=1")
		cmd.Stdout, cmd.Stderr, cmd.Stdin = os.Stdout, os.Stderr, os.Stdin
		if err := cmd.Start(); err != nil {
			log.Printf("restart: %v", err)
			return
		}
		log.Printf("restarting into the new version (pid %d)", cmd.Process.Pid)
		stop()
	}
	_ = svc.Store.FailStaleJobs(ctx)

	// Find a free port (the default may be taken by another copy).
	var ln net.Listener
	port := cfg.Port
	if os.Getenv("KLEOS_RESTART") == "1" {
		// After an update the old process is still closing: wait for our port.
		for i := 0; i < 40; i++ {
			if ln, err = net.Listen("tcp", net.JoinHostPort(cfg.Host, fmt.Sprint(port))); err == nil {
				break
			}
			time.Sleep(250 * time.Millisecond)
		}
	}
	for i := 0; ln == nil && i < 15; i++ {
		ln, err = net.Listen("tcp", net.JoinHostPort(cfg.Host, fmt.Sprint(port)))
		if err == nil {
			break
		}
		port++
	}
	if err != nil {
		return fmt.Errorf("no free port from %d: %w", cfg.Port, err)
	}
	displayHost := cfg.Host
	if cfg.Host == "0.0.0.0" || cfg.Host == "::" || cfg.Host == "" {
		displayHost = "127.0.0.1"
	}
	base := fmt.Sprintf("http://%s:%d", displayHost, port)
	writeInstance(pidFile, base)
	defer removeInstance(pidFile)
	// After an update the previous process can still run for some seconds and
	// keep the old program file: clean up again when it is surely gone.
	go func() {
		select {
		case <-ctx.Done():
		case <-time.After(2 * time.Minute):
			update.CleanupOld()
		}
	}()
	exe, _ := os.Executable()
	exposed := !isLoopbackHost(cfg.Host)

	srv := api.New(api.Deps{
		Store: svc.Store, Settings: svc.Settings, Jobs: svc.Jobs, Hub: svc.Hub, Audit: svc.Audit, Discovery: svc.Disc,
		AI: svc.AI, Creative: svc.Creative, Links: svc.Links, HTTP: svc.HTTP, Web: cfg.Web, DataDir: cfg.DataDir,
		MediaDir: svc.MediaDir, Version: cfg.Version, PreviousVersion: previous, BaseURL: base, Exe: exe, StartedAt: time.Now(), Exposed: exposed,
		Updater: upd, UpdateRepo: repoOf, Restart: restart, ClipEngine: svc.ClipEngine,
	})
	// Instagram tokens last 60 days: renew the ones older than a week daily.
	go func() {
		t := time.NewTicker(24 * time.Hour)
		defer t.Stop()
		first := time.After(5 * time.Minute)
		for {
			select {
			case <-ctx.Done():
				return
			case <-first:
			case <-t.C:
			}
			srv.SocialMaintenance(ctx)
		}
	}()
	// Keep the private links of creators fresh.
	go func() {
		t := time.NewTicker(20 * time.Minute)
		defer t.Stop()
		first := time.After(3 * time.Minute)
		for {
			select {
			case <-ctx.Done():
				return
			case <-first:
			case <-t.C:
			}
			srv.PublishCreatorLinks(ctx)
		}
	}()
	// The clip engine asks the studio's AI through this bridge.
	svc.ClipEngine.SetBridge(base + "/api/internal/llm")
	if svc.Settings.Get().ClipsMode != "external" {
		svc.ClipEngine.Kick()
	}
	defer svc.ClipEngine.Stop()
	httpSrv := &http.Server{Handler: srv.Handler(), ReadHeaderTimeout: 15 * time.Second}

	go scheduler(ctx, svc)
	go updateLoop(ctx, svc, upd, repoOf, restart)

	errCh := make(chan error, 1)
	go func() { errCh <- httpSrv.Serve(ln) }()

	log.Printf("ViewForge %s", cfg.Version)
	log.Printf("data: %s", cfg.DataDir)
	log.Printf("open: %s", base)
	if exposed {
		n, _ := svc.Store.CountUsers(ctx)
		log.Printf("listening on %s:%d (network). Team members open http://<this-machine-ip>:%d", cfg.Host, port, port)
		if n == 0 {
			log.Printf("SECURITY: no accounts yet - only this machine can use the studio until you create an admin:")
			log.Printf("  kleos user add --email you@example.com --name \"Your Name\" --password <secret>")
		}
	}
	if cfg.OpenBrowser {
		go func() {
			time.Sleep(600 * time.Millisecond)
			openBrowser(base)
		}()
	}

	select {
	case <-ctx.Done():
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	}
	log.Printf("shutting down…")
	shCtx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(shCtx)
	svc.Jobs.Shutdown(5 * time.Second)
	return nil
}

// tagRankVideos is how many recent videos of a connected channel get the
// daily tag search rank check.
const tagRankVideos = 10

// syncDueTagRanks checks once a day where the recent videos of the
// connected channels rank in the YouTube search for their first tags.
func syncDueTagRanks(ctx context.Context, svc *Services) {
	for _, j := range svc.Jobs.Active() {
		if j.Type == "tagranks" {
			return
		}
	}
	accs, err := svc.Store.ListYouTubeAccounts(ctx)
	if err != nil {
		return
	}
	for _, a := range accs {
		if a.TagRanksAt != nil && time.Since(*a.TagRanksAt) < 20*time.Hour {
			continue
		}
		c, err := svc.Store.GetCreatorByChannel(ctx, a.ChannelID)
		if err != nil {
			continue
		}
		vids, err := svc.Store.ListVideos(ctx, store.VideoFilter{CreatorID: c.ID})
		if err != nil {
			continue
		}
		sort.SliceStable(vids, func(i, j int) bool { return vids[i].PublishedAt.After(vids[j].PublishedAt) })
		var pick []model.Video
		for _, v := range vids {
			if !v.IsShort && len(v.Tags) > 0 {
				pick = append(pick, v)
				if len(pick) >= tagRankVideos {
					break
				}
			}
		}
		now := time.Now().UTC()
		acc := a
		acc.TagRanksAt = &now
		_ = svc.Store.UpdateYouTubeAccount(ctx, &acc)
		if len(pick) == 0 {
			continue
		}
		svc.Jobs.Start("tagranks", "Tag search ranks · "+c.Title, model.Job{CreatorID: c.ID, CreatedBy: "Scheduler"},
			func(ctx context.Context, ctl *jobs.Ctl) (any, error) {
				n := 0
				for i := range pick {
					ctl.Progress(float64(i)/float64(len(pick)), "Searching YouTube for the tags of "+pick[i].Title)
					if r, err := svc.Audit.CheckTagRanks(ctx, &pick[i]); err == nil {
						n += len(r)
					}
				}
				return map[string]any{"ranks": n}, nil
			})
		return // one channel per round: the searches stay slow and polite
	}
}

// scheduler re-audits tracked creators periodically (keeps history charts fresh).
// syncDueAnalytics reads the YouTube Analytics of connected channels once a day.
func syncDueAnalytics(ctx context.Context, svc *Services) {
	for _, j := range svc.Jobs.Active() {
		if j.Type == "analytics" {
			return
		}
	}
	sy := &insights.Syncer{Store: svc.Store, Settings: svc.Settings}
	for _, a := range sy.Due(ctx, 20*time.Hour) {
		chID := a.ChannelID
		svc.Jobs.Start("analytics", "YouTube Analytics · "+a.ChannelName, model.Job{CreatedBy: "Scheduler"},
			func(ctx context.Context, ctl *jobs.Ctl) (any, error) {
				return sy.SyncChannel(ctx, chID, ctl.Progress)
			})
	}
}

func scheduler(ctx context.Context, svc *Services) {
	t := time.NewTicker(20 * time.Minute)
	defer t.Stop()
	first := time.After(2 * time.Minute)
	for {
		select {
		case <-ctx.Done():
			return
		case <-first:
		case <-t.C:
		}
		syncDueAnalytics(ctx, svc)
		syncDueTagRanks(ctx, svc)
		hrs := svc.Settings.Get().AutoReauditHrs
		if hrs <= 0 {
			continue
		}
		tracked := true
		cs, err := svc.Store.ListCreators(ctx, store.CreatorFilter{Tracked: &tracked})
		if err != nil {
			continue
		}
		started := 0
		for _, c := range cs {
			if started >= 3 {
				break
			}
			if c.LastAuditAt != nil && time.Since(*c.LastAuditAt) < time.Duration(hrs)*time.Hour {
				continue
			}
			id := c.ID
			started++
			svc.Jobs.Start("audit", "Scheduled audit · "+c.Title, model.Job{CreatorID: id, CreatedBy: "Scheduler"},
				func(ctx context.Context, ctl *jobs.Ctl) (any, error) {
					cr, err := svc.Audit.AuditCreator(ctx, id, audit.Options{}, ctl.Progress)
					if err != nil {
						return nil, err
					}
					return map[string]any{"creatorId": cr.ID, "overall": cr.Scores.Overall}, nil
				})
		}
	}
}

// updateLoop checks GitHub for a new release 1 minute after start and every
// hour. With auto-update on, it installs the release when no job runs. A
// running job delays the install by a few minutes, not by an hour: the
// hourly scheduled audits start at the same minute as this check.
func updateLoop(ctx context.Context, svc *Services, upd *update.Updater, repoOf func() string, restart func()) {
	first := time.After(time.Minute)
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	var retry <-chan time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-first:
		case <-t.C:
		case <-retry:
		}
		retry = nil
		repo := repoOf()
		if repo == "" {
			continue
		}
		set := svc.Settings.Get()
		info := upd.Check(ctx, repo, set.GitHubToken)
		if !info.Available {
			continue
		}
		svc.Hub.Publish(jobs.Event{Type: "update", Data: info})
		if !set.AutoUpdate || info.DevBuild {
			continue
		}
		if len(svc.Jobs.Active()) > 0 {
			retry = time.After(updateRetryBusy)
			continue
		}
		backup := filepath.Join(filepath.Dir(svc.Store.Path()), "backups", "before-"+info.Latest+".db")
		_ = os.MkdirAll(filepath.Dir(backup), 0o755)
		if err := svc.Store.Backup(ctx, backup); err != nil {
			log.Printf("update: backup failed, update skipped: %v", err)
			continue
		}
		v, err := upd.Install(ctx, repo, set.GitHubToken)
		if err != nil {
			log.Printf("update: %v", err)
			retry = time.After(updateRetryFailed)
			continue
		}
		log.Printf("updated to %s", v)
		if a, err := svc.Store.AddActivity(ctx, model.Activity{User: "ViewForge", Kind: "system.update",
			Message: fmt.Sprintf("Updated ViewForge automatically from %s to %s", upd.Current, v)}); err == nil {
			svc.Hub.Publish(jobs.Event{Type: "activity", Data: a})
		}
		restart()
		return
	}
}

// noteVersion records the running version in the data folder and returns
// the version of the previous run when it was different ("" otherwise).
func noteVersion(dir, version string) string {
	if version == "" {
		return ""
	}
	path := filepath.Join(dir, ".version")
	b, _ := os.ReadFile(path)
	prev := strings.TrimSpace(string(b))
	if prev == version {
		return ""
	}
	_ = os.WriteFile(path, []byte(version+"\n"), 0o644)
	return prev
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}
