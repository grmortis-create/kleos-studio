package api

import (
	"net/http"

	"kleos/internal/report"
	"kleos/internal/store"
)

func (s *Server) creatorReport(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	c, err := s.Store.GetCreator(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	vs, err := s.Store.ListVideos(r.Context(), store.VideoFilter{CreatorID: id})
	if err != nil {
		fail(w, err)
		return
	}
	set := s.Settings.Get()
	lang := r.URL.Query().Get("lang")
	if lang == "" {
		lang = "el"
		if c.Language == "en" {
			lang = "en"
		}
	}
	html, err := report.Render(report.Data{Creator: c, Videos: vs, Agency: set.AgencyName, Email: set.AgencyEmail, Website: set.AgencyWebsite, Lang: lang})
	if err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if r.URL.Query().Get("download") == "1" {
		w.Header().Set("Content-Disposition", `attachment; filename="kleos-audit-`+c.ChannelID+`.html"`)
	}
	_, _ = w.Write(html)
}
