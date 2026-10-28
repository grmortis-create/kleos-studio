package creative

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"kleos/internal/model"
)

func TestMapClipStatus(t *testing.T) {
	tests := map[string]string{
		"queued":    model.JobQueued,
		"running":   model.JobRunning,
		"succeeded": model.JobDone,
		"failed":    model.JobError,
		"cancelled": model.JobCanceled,
		"canceled":  model.JobCanceled,
		"weird":     model.JobRunning,
		" Running ": model.JobRunning,
	}
	for in, want := range tests {
		if got := MapClipStatus(in); got != want {
			t.Errorf("MapClipStatus(%q) = %q, want %q", in, got, want)
		}
	}
}

// Shapes verified against the live clip system (GET /api/jobs/{id}).
const (
	jobSucceeded = `{"job":{"video_id":null,"type":"clip","title":"Clips from link","progress":1.0,
	  "params":{"action":"fetch","url":"https://www.youtube.com/watch?v=THRBZfHK8CQ","auto":true,"fast":true,"count":3},
	  "error":null,"started_at":"2026-10-24T15:18:25.806909","channel_id":null,"id":317,"status":"succeeded","current_stage":"done",
	  "result":{"clips":[26,27],"count":2,"engine":"smart","fast":true},"created_at":"2026-10-24T15:18:25.803381","finished_at":"2026-10-24T15:24:21.703275"},
	  "events":[{"job_id":317,"stage":"transcribe","level":"info","message":"Transcribing… 43%"},{"job_id":317,"stage":"done","level":"success","message":"Job complete"}]}`
	jobRender = `{"job":{"id":296,"type":"clip","status":"succeeded","progress":1.0,"current_stage":"done","params":{"action":"render","clip_id":22},
	  "result":{"rendered":1,"clips":[{"clip_id":22,"out_path":"E:\\x\\clip_22_9x16.mp4","seconds":39.0}]},"created_at":"2026-10-24T15:00:00"},"events":[]}`
	jobFailed = `{"job":{"id":315,"type":"clip","status":"failed","progress":0.1,"current_stage":"error","params":{"url":"https://youtu.be/lz4R4FHFr90"},
	  "result":{},"error":"You have requested downloading the video partially, but ffmpeg is not installed. Aborting\nTraceback ...","created_at":"2026-10-24T15:00:00"},"events":[]}`
	jobRunning = `{"job":{"id":400,"type":"clip","status":"running","progress":0.42,"current_stage":"transcribe","params":{"url":"https://www.youtube.com/shorts/abcdefghijk"},"result":null,"created_at":"2026-10-24T15:00:00"},"events":[]}`
)

func TestParseClipJob(t *testing.T) {
	tests := []struct {
		name     string
		body     string
		status   string
		progress float64
		message  string
		ids      []string
		videoID  string
	}{
		{"succeeded", jobSucceeded, model.JobDone, 1, "Job complete", []string{"26", "27"}, "THRBZfHK8CQ"},
		{"render result objects", jobRender, model.JobDone, 1, "done", []string{"22"}, ""},
		{"failed", jobFailed, model.JobError, 0.1, "You have requested downloading the video partially, but ffmpeg is not installed. Aborting", nil, "lz4R4FHFr90"},
		{"running", jobRunning, model.JobRunning, 0.42, "transcribe", nil, "abcdefghijk"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			job, ids, err := parseClipJob([]byte(tt.body))
			if err != nil {
				t.Fatal(err)
			}
			if job.Status != tt.status || job.Progress != tt.progress || job.Message != tt.message || job.VideoID != tt.videoID {
				t.Errorf("job = status %q progress %v message %q video %q", job.Status, job.Progress, job.Message, job.VideoID)
			}
			if !reflect.DeepEqual(ids, tt.ids) {
				t.Errorf("ids = %v, want %v", ids, tt.ids)
			}
			if job.ExternalID == "" || job.CreatedAt.IsZero() || len(job.Raw) == 0 {
				t.Errorf("job meta = %+v", job)
			}
		})
	}
	if _, _, err := parseClipJob([]byte(`{"detail":"job not found"}`)); err == nil {
		t.Error("missing job accepted")
	}
}

func TestClipFetchBody(t *testing.T) {
	body, err := clipFetchBody(ClipRequest{URL: "https://youtu.be/abc", Keyterms: []string{" Kai ", ""}, Instructions: "funny moments", Fast: true, TitleCard: true})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"url": "https://youtu.be/abc", "count": 5, "aspect": "9:16", "layout": "auto", "pacing": "tight",
		"caption_preset": "pop", "title_card": true, "auto": true, "fast": true,
		"clip_request": "funny moments", "keyterms": []string{"Kai"},
	}
	if !reflect.DeepEqual(body, want) {
		t.Errorf("body = %v\nwant   %v", body, want)
	}
	body, _ = clipFetchBody(ClipRequest{URL: "https://youtu.be/abc", Count: 99})
	if body["count"] != 20 || body["clip_request"] != nil || body["keyterms"] != nil {
		t.Errorf("clamped body = %v", body)
	}
	for _, bad := range []string{"", "ftp://x/y", "not a url", "https://"} {
		if _, err := clipFetchBody(ClipRequest{URL: bad}); err == nil {
			t.Errorf("url %q accepted", bad)
		}
	}
}

func TestMapClip(t *testing.T) {
	score := 74.0
	c := mapClip(clipRecord{ID: "36", Caption: "Call Me A Maggot\nsecond line", Hashtags: []string{"#shorts", " battle rap ", "#"}, StartSec: 57.31, EndSec: 85.73, Score: &score}, EngineExternal)
	want := model.Clip{
		ID: "36", Title: "Call Me A Maggot", Description: "Call Me A Maggot\nsecond line", Tags: []string{"shorts", "battle rap"},
		StartSec: 57.31, EndSec: 85.73, Score: 74, URL: "/api/clips/file/36", ThumbURL: "/api/clips/thumb/36",
	}
	if !reflect.DeepEqual(c, want) {
		t.Errorf("clip = %+v\nwant   %+v", c, want)
	}
	// Clip ids of the two engines overlap: built-in clips carry the engine.
	if b := mapClip(clipRecord{ID: "36"}, EngineBuiltin); b.URL != "/api/clips/file/36?engine=builtin" || b.ThumbURL != "/api/clips/thumb/36?engine=builtin" {
		t.Errorf("built-in clip URLs = %s %s", b.URL, b.ThumbURL)
	}
}

// fakeBuiltin is a built-in engine that runs at url (or is not installed).
type fakeBuiltin struct {
	installed bool
	url       string
	started   int
}

func (f *fakeBuiltin) Installed() bool { return f.installed }
func (f *fakeBuiltin) URL() string {
	if f.started > 0 {
		return f.url
	}
	return ""
}
func (f *fakeBuiltin) EnsureRunning(context.Context) (string, error) { f.started++; return f.url, nil }
func (f *fakeBuiltin) Kick()                                         {}

func TestActiveEngineAndEndpoint(t *testing.T) {
	ctx := context.Background()
	b := &fakeBuiltin{url: "http://127.0.0.1:7690"}
	cfg := withDefaults(Config{Builtin: b})
	if activeEngine(cfg) != EngineExternal {
		t.Fatal("auto mode uses the external system while the built-in engine is not installed")
	}
	b.installed = true
	if activeEngine(cfg) != EngineBuiltin {
		t.Fatal("auto mode prefers the installed built-in engine")
	}
	cfg.ClipsMode = EngineExternal
	if activeEngine(cfg) != EngineExternal {
		t.Fatal("explicit external mode")
	}
	// Status checks do not block on a start; jobs start the engine.
	cfg.ClipsMode = EngineBuiltin
	if _, err := endpoint(ctx, cfg, "", false); !errors.Is(err, ErrOffline) {
		t.Fatalf("status endpoint of a stopped engine = %v", err)
	}
	ep, err := endpoint(ctx, cfg, "", true)
	if err != nil || ep.base != "http://127.0.0.1:7690" || ep.engine != EngineBuiltin || b.started != 1 {
		t.Fatalf("endpoint = %+v %v (started %d)", ep, err, b.started)
	}
	// Old jobs of the external system keep using it.
	if ep, _ := endpoint(ctx, cfg, EngineExternal, true); ep.base != DefaultClipsURL {
		t.Fatalf("external endpoint = %+v", ep)
	}
}

func TestClipsAgainstFakeServer(t *testing.T) {
	var posted map[string]any
	mux := http.NewServeMux()
	mux.HandleFunc("/api/health", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"ok":true,"app":"YouTube Automation Studio","ts":"2026-10-27T15:43:17"}`)
	})
	mux.HandleFunc("/api/clips/engine", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"available":true,"reason":"","mode":"smart","caption_presets":[{"id":"pop","name":"Pop","description":"d","preview_colors":{"primary":"#FFFFFF"}}],"layouts":[{"id":"auto","name":"Smart"},{"id":"fit","name":"Whole frame"}],"defaults":{"caption_preset":"pop","layout":"auto","pacing":"tight","title_card":true}}`)
	})
	mux.HandleFunc("/api/clips/fetch", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s", r.Method)
		}
		_ = json.NewDecoder(r.Body).Decode(&posted)
		_, _ = io.WriteString(w, `{"job_id":317}`)
	})
	mux.HandleFunc("/api/jobs/317", func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, jobSucceeded) })
	mux.HandleFunc("/api/jobs/999", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"detail":"job not found"}`)
	})
	mux.HandleFunc("/api/clips/26", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"id":26,"title":"Kai Died","caption":"Kai Died","hashtags":["gaming"],"start_sec":1,"end_sec":30,"score":86.0,"status":"ready"}`)
	})
	mux.HandleFunc("/api/clips/27", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"detail":"clip not found"}`)
	})
	mux.HandleFunc("/api/clips", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("limit") != "5" {
			t.Errorf("limit = %q", r.URL.Query().Get("limit"))
		}
		_, _ = io.WriteString(w, `[{"id":36,"title":"A","score":74.0,"hashtags":null},{"id":35,"title":"B","score":null}]`)
	})
	mux.HandleFunc("/api/clips/26/file", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "video/mp4")
		_, _ = io.WriteString(w, "MP4DATA")
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	svc, _ := newTestService(t, Config{ClipsURL: srv.URL}, nil)
	ctx := context.Background()

	st := svc.ClipsStatus(ctx)
	if !st.Online || !st.EngineAvailable || st.App != "YouTube Automation Studio" || !reflect.DeepEqual(st.CaptionPresets, []string{"pop"}) ||
		!reflect.DeepEqual(st.Layouts, []string{"auto", "fit"}) || st.PresetDetails[0].Colors["primary"] != "#FFFFFF" || st.Mode != "smart" {
		t.Errorf("status = %+v", st)
	}

	id, err := svc.StartClips(ctx, ClipRequest{URL: "https://www.youtube.com/watch?v=THRBZfHK8CQ", Count: 3, Fast: true})
	if err != nil || id != "317" {
		t.Fatalf("StartClips = %q, %v", id, err)
	}
	if posted["url"] != "https://www.youtube.com/watch?v=THRBZfHK8CQ" || posted["count"] != float64(3) || posted["auto"] != true {
		t.Errorf("posted = %v", posted)
	}

	job, err := svc.ClipJobStatus(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if job.Status != model.JobDone || len(job.Clips) != 2 || job.Clips[0].Score != 86 || job.Clips[0].Title != "Kai Died" || job.Clips[1].ID != "27" || job.Clips[1].URL != "/api/clips/file/27" {
		t.Errorf("job = %+v", job)
	}
	if _, err := svc.ClipJobStatus(ctx, "999"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown job err = %v", err)
	}
	if _, err := svc.ClipJobStatus(ctx, "../etc"); !errors.Is(err, ErrNotFound) {
		t.Errorf("bad id err = %v", err)
	}

	clips, err := svc.ListClips(ctx, 5)
	if err != nil || len(clips) != 2 || clips[0].ID != "36" || clips[1].Score != 0 {
		t.Errorf("ListClips = %+v, %v", clips, err)
	}

	rc, ct, err := svc.ClipFile(ctx, "26", false)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(rc)
	rc.Close()
	if ct != "video/mp4" || string(b) != "MP4DATA" {
		t.Errorf("ClipFile = %q %q", ct, b)
	}
	if _, _, err := svc.ClipFile(ctx, "27", true); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing thumb err = %v", err)
	}
	if _, _, err := svc.ClipFile(ctx, "1/../2", false); !errors.Is(err, ErrNotFound) {
		t.Errorf("bad clip id err = %v", err)
	}
}

func TestYouTubeID(t *testing.T) {
	tests := map[string]string{
		"https://www.youtube.com/watch?v=THRBZfHK8CQ&t=10": "THRBZfHK8CQ",
		"https://youtu.be/lz4R4FHFr90?si=x":                "lz4R4FHFr90",
		"https://m.youtube.com/shorts/abcdefghijk":         "abcdefghijk",
		"https://www.twitch.tv/videos/2312834147":          "",
		"https://youtube.com/watch?v=short":                "",
	}
	for in, want := range tests {
		if got := youTubeID(in); got != want {
			t.Errorf("youTubeID(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseClipTime(t *testing.T) {
	got := parseClipTime("2026-10-24T15:18:25.806909")
	want := time.Date(2026, 10, 24, 15, 18, 25, 806909000, time.Local)
	if !got.Equal(want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if !parseClipTime("2026-10-24T15:18:25Z").Equal(time.Date(2026, 10, 24, 15, 18, 25, 0, time.UTC)) {
		t.Error("RFC3339 not parsed")
	}
	if !parseClipTime("garbage").IsZero() {
		t.Error("garbage parsed")
	}
}

// liveClips returns a service pointed at the real clip system, or skips.
func liveClips(t *testing.T) *Service {
	t.Helper()
	if testing.Short() {
		t.Skip("live check skipped in -short mode")
	}
	svc, _ := newTestService(t, Config{}, nil) // default ClipsURL
	if !svc.ClipsStatus(context.Background()).Online {
		t.Skip("clip system not running on " + DefaultClipsURL)
	}
	return svc
}

// TestLiveClipSystem only performs GET requests against the user's clip system.
func TestLiveClipSystem(t *testing.T) {
	svc := liveClips(t)
	ctx := context.Background()
	st := svc.ClipsStatus(ctx)
	if st.App == "" || len(st.CaptionPresets) == 0 || len(st.Layouts) == 0 {
		t.Errorf("status = %+v", st)
	}
	clips, err := svc.ListClips(ctx, 5)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("live: app=%q engine=%v presets=%d layouts=%v clips=%d", st.App, st.EngineAvailable, len(st.CaptionPresets), st.Layouts, len(clips))
	if len(clips) == 0 {
		return
	}
	c := clips[0]
	if c.ID == "" || c.URL != "/api/clips/file/"+c.ID || c.Score < 0 || c.Score > 100 {
		t.Errorf("clip = %+v", c)
	}
	one, err := svc.GetClip(ctx, c.ID)
	if err != nil || one.ID != c.ID {
		t.Errorf("GetClip = %+v, %v", one, err)
	}
	rc, ct, err := svc.ClipFile(ctx, c.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	n, _ := io.Copy(io.Discard, rc)
	rc.Close()
	if !strings.HasPrefix(ct, "image/") || n == 0 {
		t.Errorf("thumb = %s, %d bytes", ct, n)
	}

	// Map an existing finished clip job (found through GET /api/jobs).
	var jobs []struct {
		ID     int    `json:"id"`
		Type   string `json:"type"`
		Status string `json:"status"`
	}
	if err := getJSON(ctx, svc.conf().HTTP, svc.conf().ClipsURL+"/api/jobs?limit=200", &jobs); err != nil {
		t.Fatal(err)
	}
	for _, j := range jobs {
		if j.Type != "clip" {
			continue
		}
		job, err := svc.ClipJobStatus(ctx, strconv.Itoa(j.ID))
		if err != nil {
			t.Fatal(err)
		}
		if job.Status != MapClipStatus(j.Status) {
			t.Errorf("job %d status %q -> %q", j.ID, j.Status, job.Status)
		}
		t.Logf("live job %s: %s %.0f%% %q clips=%d", job.ExternalID, job.Status, job.Progress*100, job.Message, len(job.Clips))
		break
	}
}
