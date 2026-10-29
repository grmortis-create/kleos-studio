package api

import (
	"context"
	"net/http"
	"net/http/httputil"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Clip editor pass-through: the browser talks to the built-in clip engine
// through the studio (same sign-in and roles), e.g.
//
//	GET  /api/clipengine/x/clips/12/project
//	GET  /api/clipengine/x/clips/12/source.mp4   (Range requests for seeking)
//	POST /api/clipengine/x/clips/12/render
//
// Only clip and job paths are forwarded.
var clipProxyPath = regexp.MustCompile(`^(clips/[0-9]{1,18}(/[A-Za-z0-9._/-]*)?|jobs/[0-9]{1,18}(/cancel)?)$`)

func (s *Server) clipEngineProxy(w http.ResponseWriter, r *http.Request) {
	p := strings.TrimPrefix(r.PathValue("path"), "/")
	if !clipProxyPath.MatchString(p) || strings.Contains(p, "..") {
		writeErr(w, http.StatusNotFound, "unknown clip engine path")
		return
	}
	if s.ClipEngine == nil {
		writeErr(w, http.StatusServiceUnavailable, "the built-in clip engine is not in this build")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	base, err := s.ClipEngine.EnsureRunning(ctx)
	cancel()
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, "%v", err)
		return
	}
	target, err := url.Parse(base)
	if err != nil {
		fail(w, err)
		return
	}
	proxy := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			pr.Out.URL.Path = "/api/" + p
			pr.Out.URL.RawPath = ""
			pr.Out.Host = target.Host
			// The engine needs nothing from the studio session.
			pr.Out.Header.Del("Cookie")
			pr.Out.Header.Del("Authorization")
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			writeErr(w, http.StatusBadGateway, "clip engine: %v", err)
		},
	}
	proxy.ServeHTTP(w, r)
}
