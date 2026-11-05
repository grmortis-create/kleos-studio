// Package api is the REST + SSE API of ViewForge and serves the web UI.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"kleos/internal/ai"
	"kleos/internal/analysis"
	"kleos/internal/audit"
	"kleos/internal/clipengine"
	"kleos/internal/creative"
	"kleos/internal/discovery"
	"kleos/internal/jobs"
	"kleos/internal/model"
	"kleos/internal/settings"
	"kleos/internal/store"
	"kleos/internal/update"
)

// Deps are the services the API needs.
type Deps struct {
	Store     *store.Store
	Settings  *settings.Manager
	Jobs      *jobs.Manager
	Hub       *jobs.Hub
	Audit     *audit.Service
	Discovery *discovery.Service
	AI        *ai.Manager
	Creative  *creative.Service
	Links     *analysis.LinkChecker
	HTTP      *http.Client
	Web       fs.FS // embedded UI (dist); nil in dev
	DataDir   string
	MediaDir  string
	Version   string
	// PreviousVersion is the version of the last run when it was different
	// (the studio was updated); "" otherwise.
	PreviousVersion string
	ClipEngine      *clipengine.Manager // built-in clip engine (nil in tests)
	BaseURL         string              // e.g. http://127.0.0.1:7654
	Exe             string              // path of the running binary (for MCP config snippets)
	StartedAt       time.Time
	Exposed         bool // listening beyond loopback (LAN / server): open mode is limited to loopback clients

	Updater    *update.Updater
	UpdateRepo func() string // GitHub repository used for updates
	Restart    func()        // restart into a freshly installed version
}

// Server is the HTTP API.
type Server struct {
	channelCache  sync.Map  // what YouTube says about a channel, for a short time (report.go)
	brandSeedOnce sync.Once // the research list of sponsors enters once (brands.go)
	Deps
	mux *http.ServeMux

	provMu    sync.Mutex
	provCache []model.AIProvider
	provAt    time.Time
}

// New builds the server and its routes.
func New(d Deps) *Server {
	s := &Server{Deps: d, mux: http.NewServeMux()}
	s.routes()
	return s
}

// Handler returns the root handler.
func (s *Server) Handler() http.Handler {
	return s.recoverer(s.logger(s.mux))
}

type ctxKey int

const userKey ctxKey = 1

// localUser is used when the studio runs without accounts (single user).
var localUser = &model.User{ID: 0, Name: "You", Email: "", Role: model.RoleAdmin, Color: "#9085e9"}

func userOf(r *http.Request) *model.User {
	if u, ok := r.Context().Value(userKey).(*model.User); ok && u != nil {
		return u
	}
	return localUser
}

func userName(r *http.Request) string { return userOf(r).Name }

// handle registers an API route. minRole: "" public, viewer, editor, admin.
func (s *Server) handle(pattern, minRole string, h func(http.ResponseWriter, *http.Request)) {
	s.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		if minRole != "" {
			u, ok := s.authenticate(w, r)
			if !ok {
				return
			}
			if !roleAllows(u.Role, minRole) {
				writeErr(w, http.StatusForbidden, "your role (%s) cannot do this", u.Role)
				return
			}
			r = r.WithContext(context.WithValue(r.Context(), userKey, u))
		}
		h(w, r)
	})
}

func roleAllows(have, need string) bool {
	rank := map[string]int{model.RoleViewer: 1, model.RoleEditor: 2, model.RoleAdmin: 3}
	return rank[have] >= rank[need]
}

const sessionCookie = "kleos_session"

// authenticate resolves the user. With no accounts the studio is open (local mode).
func (s *Server) authenticate(w http.ResponseWriter, r *http.Request) (*model.User, bool) {
	ctx := r.Context()
	if auth := r.Header.Get("Authorization"); strings.HasPrefix(auth, "Bearer ") {
		tok := strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
		if u, ok := s.Store.TokenUser(ctx, tok); ok {
			if u == nil {
				u = &model.User{Name: "API", Role: model.RoleEditor}
			}
			return u, true
		}
		writeErr(w, http.StatusUnauthorized, "invalid API token")
		return nil, false
	}
	n, err := s.Store.CountUsers(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "%v", err)
		return nil, false
	}
	if n == 0 {
		if (s.Exposed || proxied(r)) && !localRequest(r) {
			writeErr(w, http.StatusUnauthorized, "this studio is shared: create the first admin account on the studio computer (Settings → Team & API, or `kleos user add --email you@example.com --name You --password ...`) and sign in")
			return nil, false
		}
		return localUser, true
	}
	if c, err := r.Cookie(sessionCookie); err == nil {
		if u, err := s.Store.SessionUser(ctx, c.Value); err == nil {
			return u, true
		}
	}
	writeErr(w, http.StatusUnauthorized, "please sign in")
	return nil, false
}

// proxied reports whether the request came through a tunnel or reverse proxy
// (Cloudflare Tunnel, nginx, Caddy ...). Such requests arrive from 127.0.0.1
// but come from the internet, so they must never get the open local mode.
func proxied(r *http.Request) bool {
	for _, h := range []string{"Cf-Connecting-Ip", "Cf-Ray", "X-Forwarded-For", "X-Real-Ip", "Forwarded"} {
		if r.Header.Get(h) != "" {
			return true
		}
	}
	return false
}

// localRequest is true only for requests made on this machine directly.
func localRequest(r *http.Request) bool {
	return !proxied(r) && isLoopback(r.RemoteAddr)
}

func isLoopback(remote string) bool {
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		host = remote
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

type apiError struct {
	Error string `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func writeErr(w http.ResponseWriter, status int, format string, args ...any) {
	writeJSON(w, status, apiError{Error: fmt.Sprintf(format, args...)})
}

func ok(w http.ResponseWriter, v any) { writeJSON(w, http.StatusOK, v) }

func fail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeErr(w, http.StatusNotFound, "not found")
	case errors.Is(err, context.Canceled):
		writeErr(w, 499, "request canceled")
	default:
		writeErr(w, http.StatusBadRequest, "%v", err)
	}
}

func decode(r *http.Request, v any) error {
	body := http.MaxBytesReader(nil, r.Body, 32<<20)
	dec := json.NewDecoder(body)
	if err := dec.Decode(v); err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("invalid JSON body: %w", err)
	}
	return nil
}

func pathInt(r *http.Request, name string) (int64, error) {
	v, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid %s", name)
	}
	return v, nil
}

func queryInt(r *http.Request, name string, def int) int {
	if v, err := strconv.Atoi(r.URL.Query().Get(name)); err == nil {
		return v
	}
	return def
}

func (s *Server) activity(r *http.Request, kind, msg string, creatorID int64, videoID string) {
	a, err := s.Store.AddActivity(context.Background(), model.Activity{User: userName(r), Kind: kind, Message: msg, CreatorID: creatorID, VideoID: videoID})
	if err == nil {
		s.Hub.Publish(jobs.Event{Type: "activity", Data: a})
	}
}

func (s *Server) activityAs(user, kind, msg string, creatorID int64, videoID string) {
	a, err := s.Store.AddActivity(context.Background(), model.Activity{User: user, Kind: kind, Message: msg, CreatorID: creatorID, VideoID: videoID})
	if err == nil {
		s.Hub.Publish(jobs.Event{Type: "activity", Data: a})
	}
}

// ---------------------------------------------------------------------------
// middleware
// ---------------------------------------------------------------------------

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (s *Server) logger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: 200}
		next.ServeHTTP(sw, r)
		if strings.HasPrefix(r.URL.Path, "/api/") && r.URL.Path != "/api/events" {
			d := time.Since(start)
			if sw.status >= 400 || d > 2*time.Second {
				log.Printf("%s %s -> %d (%s)", r.Method, r.URL.Path, sw.status, d.Round(time.Millisecond))
			}
		}
	})
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if p := recover(); p != nil {
				log.Printf("panic %s %s: %v", r.Method, r.URL.Path, p)
				writeErr(w, http.StatusInternalServerError, "internal error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// ---------------------------------------------------------------------------
// static: web UI + media
// ---------------------------------------------------------------------------

func (s *Server) serveMedia(w http.ResponseWriter, r *http.Request) {
	rel := strings.TrimPrefix(r.URL.Path, "/media/")
	clean := path.Clean("/" + rel)
	if strings.Contains(clean, "..") {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=86400")
	http.ServeFile(w, r, s.MediaDir+clean)
}

func (s *Server) serveWeb(w http.ResponseWriter, r *http.Request) {
	if s.Web == nil {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<!doctype html><meta charset="utf-8"><title>ViewForge</title>
<body style="font-family:system-ui;background:#0c0c0e;color:#eee;padding:40px">
<h1>ViewForge API is running</h1><p>The web UI is not built into this binary. Run <code>npm run dev</code> in <code>web/</code> (development) or build with <code>scripts/build</code>.</p></body>`)
		return
	}
	p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if p == "" {
		p = "index.html"
	}
	if f, err := s.Web.Open(p); err == nil {
		st, _ := f.Stat()
		f.Close()
		if st != nil && !st.IsDir() {
			if strings.HasPrefix(p, "assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			http.ServeFileFS(w, r, s.Web, p)
			return
		}
	}
	// SPA fallback
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFileFS(w, r, s.Web, "index.html")
}
