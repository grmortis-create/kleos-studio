package api

import (
	"bytes"
	"context"
	"errors"
	"log"
	"net/http"
	"sync"
	"time"

	"kleos/internal/insights"
	"kleos/internal/model"
	"kleos/internal/report"
	"kleos/internal/settings"
	"kleos/internal/store"
	"kleos/internal/youtube"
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
	s.sendReport(w, r, html, "viewforge-audit-"+c.ChannelID)
}

// sendReport answers with a report page. format=pdf prints it with the browser
// of this computer. Without such a browser, the page opens the print dialog.
func (s *Server) sendReport(w http.ResponseWriter, r *http.Request, html []byte, name string) {
	if r.URL.Query().Get("format") == "pdf" {
		pdf, err := report.HTMLToPDF(r.Context(), html)
		if err == nil {
			w.Header().Set("Content-Type", "application/pdf")
			w.Header().Set("Content-Disposition", `inline; filename="`+name+`.pdf"`)
			_, _ = w.Write(pdf)
			return
		}
		log.Printf("report pdf: %v", err)
		html = bytes.Replace(html, []byte("</body>"), []byte("<script>window.addEventListener('load',function(){window.print()})</script></body>"), 1)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if r.URL.Query().Get("download") == "1" {
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`.html"`)
	}
	_, _ = w.Write(html)
}

// reportLang is the language of a report: the one asked for, or the creator's.
func reportLang(r *http.Request, c *model.Creator) string {
	if l := r.URL.Query().Get("lang"); l == "el" || l == "en" {
		return l
	}
	if c.Language == "en" {
		return "en"
	}
	return "el"
}

// channelProblem is a reason that the user can act on.
type channelProblem string

func (e channelProblem) Error() string { return string(e) }

// channelOf loads what the reports need of a connected channel.
func (s *Server) channelOf(ctx context.Context, c *model.Creator) ([]model.Video, []model.VideoDay, string, error) {
	acc := s.perfAccountOf(ctx, c.ChannelID)
	if !acc.Connected || !acc.Analytics {
		return nil, nil, "", channelProblem("this report needs the real YouTube data - connect the channel in Settings → Publishing")
	}
	vids, err := s.Store.ListVideos(ctx, store.VideoFilter{CreatorID: c.ID})
	if err != nil {
		return nil, nil, "", err
	}
	ids := make([]string, 0, len(vids))
	for _, v := range vids {
		ids = append(ids, v.ID)
	}
	rows, err := s.Store.VideoDays(ctx, ids, "", "")
	if err != nil {
		return nil, nil, "", err
	}
	last := insights.LastDay(rows)
	if last == "" {
		return nil, nil, "", channelProblem("no YouTube Analytics data yet - sync the channel first (Performance → Sync now)")
	}
	return vids, rows, last, nil
}

// channelData is channelOf for a request: it answers with the error itself.
func (s *Server) channelData(w http.ResponseWriter, r *http.Request) (*model.Creator, []model.Video, []model.VideoDay, string, bool) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return nil, nil, nil, "", false
	}
	c, err := s.Store.GetCreator(r.Context(), id)
	if err != nil {
		fail(w, err)
		return nil, nil, nil, "", false
	}
	vids, rows, last, err := s.channelOf(r.Context(), c)
	if err != nil {
		var p channelProblem
		if errors.As(err, &p) {
			writeErr(w, http.StatusBadRequest, "%s", string(p))
		} else {
			fail(w, err)
		}
		return nil, nil, nil, "", false
	}
	return c, vids, rows, last, true
}

// GET /api/creators/{id}/results?month=2026-10&lang=el&format=pdf
func (s *Server) creatorResults(w http.ResponseWriter, r *http.Request) {
	c, vids, rows, last, good := s.channelData(w, r)
	if !good {
		return
	}
	month := r.URL.Query().Get("month")
	start, err := time.Parse("2006-01", month)
	if err != nil {
		start = time.Now().UTC().AddDate(0, -1, 0)
		start = time.Date(start.Year(), start.Month(), 1, 0, 0, 0, 0, time.UTC)
		month = start.Format("2006-01")
	}
	const day = "2006-01-02"
	from := start.Format(day)
	to := start.AddDate(0, 1, -1).Format(day)
	if last < to {
		to = last
	}
	if to < from {
		writeErr(w, http.StatusBadRequest, "no data for this month yet - the newest data is from %s", last)
		return
	}
	endT, _ := time.Parse(day, to)
	n := int(endT.Sub(start).Hours()/24) + 1
	prevTo := start.AddDate(0, 0, -1)
	prevFrom := prevTo.AddDate(0, 0, -(n - 1))

	byVideo := map[string][]model.VideoDay{}
	for _, d := range rows {
		byVideo[d.VideoID] = append(byVideo[d.VideoID], d)
	}
	byID := make(map[string]model.Video, len(vids))
	for _, v := range vids {
		byID[v.ID] = v
	}
	changes, err := s.Store.ListChanges(r.Context(), "", c.ID, 500)
	if err != nil {
		fail(w, err)
		return
	}
	alerts, _, err := s.computeAlerts(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	var next []model.Alert
	for _, a := range alerts {
		if a.CreatorID == c.ID && a.Status == "open" && len(next) < 5 {
			next = append(next, a)
		}
	}
	lastT, _ := time.Parse(day, last)
	chRows := s.channelRows(r.Context(), c.ChannelID, lastT)
	set := s.Settings.Get()
	html, err := report.RenderResults(report.ResultsData{Creator: c, Month: month, From: from, To: to,
		Current:  insights.MergeChannel(insights.Summarize(chRows, from, to, n), insights.Summarize(rows, from, to, n), len(chRows) > 0),
		Previous: insights.MergeChannel(insights.Summarize(chRows, prevFrom.Format(day), prevTo.Format(day), n), insights.Summarize(rows, prevFrom.Format(day), prevTo.Format(day), n), len(chRows) > 0),
		Rows:     report.BuildResultRows(changes, byID, byVideo, from, start.AddDate(0, 1, -1).Format(day), last),
		Top:      report.TopVideos(vids, byVideo, from, to, 5, false),
		Best:     report.BestThumbs(vids, byVideo, from, to, 3),
		Next:     next, Agency: set.AgencyName, Email: set.AgencyEmail, Website: set.AgencyWebsite, Lang: reportLang(r, c)})
	if err != nil {
		fail(w, err)
		return
	}
	s.sendReport(w, r, html, "viewforge-results-"+c.ChannelID+"-"+month)
}

// creatorAppDays is how far back the creator app shows changes.
const creatorAppDays = 120

// creatorAppPage makes the page for the creator. It holds only what the
// agreement lets the creator see: an alert with the action "report" stays inside
// the agency. lang "" means the creator's language.
func (s *Server) creatorAppPage(ctx context.Context, c *model.Creator, lang string) ([]byte, error) {
	vids, rows, last, err := s.channelOf(ctx, c)
	if err != nil {
		return nil, err
	}
	if lang == "" {
		lang = "el"
		if c.Language == "en" {
			lang = "en"
		}
	}
	byVideo := map[string][]model.VideoDay{}
	for _, d := range rows {
		byVideo[d.VideoID] = append(byVideo[d.VideoID], d)
	}
	byID := make(map[string]model.Video, len(vids))
	for _, v := range vids {
		byID[v.ID] = v
	}
	changes, err := s.Store.ListChanges(ctx, "", c.ID, 500)
	if err != nil {
		return nil, err
	}
	alerts, _, err := s.computeAlerts(ctx)
	if err != nil {
		return nil, err
	}
	var visible []model.Alert
	for _, a := range alerts {
		if a.CreatorID == c.ID && a.Status == "open" && a.Action != model.ActionReport {
			visible = append(visible, a)
		}
	}
	now := time.Now().UTC()
	const day = "2006-01-02"
	set := s.Settings.Get()
	// All uploads: the live streams too, which an audit does not read.
	allVideos := vids
	if live := s.channelLives(ctx, c.ChannelID); len(live) > 0 {
		ids := make([]string, 0, len(live))
		for _, v := range live {
			ids = append(ids, v.ID)
		}
		if liveRows, err := s.Store.VideoDays(ctx, ids, "", ""); err == nil {
			rows = append(rows, liveRows...)
		}
		allVideos = append(append([]model.Video(nil), vids...), live...)
	}
	reviews, _ := s.Store.RetentionReviews(ctx)
	end, _ := time.Parse(day, last)
	return report.RenderCreatorApp(report.AppData{Creator: c, Videos: allVideos, Rows: rows, ChannelRows: s.channelRows(ctx, c.ChannelID, end), LastDay: last,
		Results: report.BuildResultRows(changes, byID, byVideo, now.AddDate(0, 0, -creatorAppDays).Format(day), now.Format(day), last),
		Alerts:  visible, Audience: s.channelAudience(ctx, c.ChannelID, end), Reviews: reviews,
		Agency: set.AgencyName, Email: set.AgencyEmail, Website: set.AgencyWebsite, Lang: lang, Now: time.Now()})
}

// channelCacheTTL: the numbers of a channel change about once a day.
const channelCacheTTL = time.Hour

type channelCacheEntry struct {
	at       time.Time
	rows     []model.VideoDay
	audience report.AppAudience
	lives    []model.Video
	failed   bool
}

// channelExtraTimeout limits the YouTube calls of one page.
const channelExtraTimeout = 2 * time.Minute

func (s *Server) cachedChannel(channelID, kind string, load func() channelCacheEntry) channelCacheEntry {
	key := kind + ":" + channelID
	if v, ok := s.channelCache.Load(key); ok {
		if e := v.(channelCacheEntry); time.Since(e.at) < channelCacheTTL {
			return e
		}
	}
	e := load()
	e.at = time.Now()
	// A failed call must not hide the data for a whole hour.
	if !e.failed {
		s.channelCache.Store(key, e)
	}
	return e
}

// channelRows returns the totals of the whole channel per day, or nil.
func (s *Server) channelRows(ctx context.Context, channelID string, end time.Time) []model.VideoDay {
	return s.cachedChannel(channelID, "rows", func() channelCacheEntry {
		ctx, cancel := context.WithTimeout(ctx, channelExtraTimeout)
		defer cancel()
		tok, err := s.syncer().Token(ctx, channelID)
		if err != nil {
			return channelCacheEntry{failed: true}
		}
		rows, err := youtube.ChannelDaily(ctx, tok, end.AddDate(0, 0, -200), end)
		if err != nil {
			log.Printf("channel totals: %v", err)
			return channelCacheEntry{failed: true}
		}
		return channelCacheEntry{rows: rows}
	}).rows
}

// channelAudience returns who watches the channel. A part that fails stays empty.
func (s *Server) channelAudience(ctx context.Context, channelID string, end time.Time) report.AppAudience {
	return s.cachedChannel(channelID, "audience", func() channelCacheEntry {
		ctx, cancel := context.WithTimeout(ctx, channelExtraTimeout)
		defer cancel()
		tok, err := s.syncer().Token(ctx, channelID)
		if err != nil {
			return channelCacheEntry{failed: true}
		}
		start90, start28 := end.AddDate(0, 0, -89), end.AddDate(0, 0, -27)
		failed := false
		var a report.AppAudience
		var mu sync.Mutex
		var wg sync.WaitGroup
		run := func(fn func() error) {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if err := fn(); err != nil {
					log.Printf("channel audience: %v", err)
					mu.Lock()
					failed = true
					mu.Unlock()
				}
			}()
		}
		named := func(dim string, start time.Time, into *[]youtube.NamedViews) {
			run(func() error {
				rows, err := youtube.ViewsBy(ctx, tok, dim, start, end)
				mu.Lock()
				*into = rows
				mu.Unlock()
				return err
			})
		}
		named("insightTrafficSourceType", start90, &a.Traffic)
		named("deviceType", start90, &a.Devices)
		named("subscribedStatus", start90, &a.Subscribed)
		named("creatorContentType", start28, &a.Content)
		run(func() error {
			rows, err := youtube.AudienceAgeGender(ctx, tok, start90, end)
			mu.Lock()
			a.AgeGender = rows
			mu.Unlock()
			return err
		})
		run(func() error {
			rows, err := youtube.AudienceCountries(ctx, tok, start90, end, 0)
			mu.Lock()
			a.Countries = rows
			mu.Unlock()
			return err
		})
		wg.Wait()
		return channelCacheEntry{audience: a, failed: failed}
	}).audience
}

// channelLives returns the live streams of a channel from its public pages.
func (s *Server) channelLives(ctx context.Context, channelID string) []model.Video {
	return s.cachedChannel(channelID, "lives", func() channelCacheEntry {
		ctx, cancel := context.WithTimeout(ctx, channelExtraTimeout)
		defer cancel()
		list, err := s.Audit.YouTube().ListVideos(ctx, channelID, youtube.ListOptions{Max: settings.MaxVideosPerAudit, IncludeLive: true, SkipComments: true})
		if err != nil {
			log.Printf("channel live streams: %v", err)
			return channelCacheEntry{failed: true}
		}
		var live []model.Video
		for _, v := range list {
			if v.IsLive {
				live = append(live, v)
			}
		}
		return channelCacheEntry{lives: live}
	}).lives
}

// GET /api/creators/{id}/app?lang=el&download=1
func (s *Server) creatorApp(w http.ResponseWriter, r *http.Request) {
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
	html, err := s.creatorAppPage(r.Context(), c, reportLang(r, c))
	if err != nil {
		var p channelProblem
		if errors.As(err, &p) {
			writeErr(w, http.StatusBadRequest, "%s", string(p))
		} else {
			fail(w, err)
		}
		return
	}
	s.sendReport(w, r, html, "viewforge-app-"+c.ChannelID)
}

// GET /api/creators/{id}/media-kit?days=90&lang=el&format=pdf
func (s *Server) creatorMediaKit(w http.ResponseWriter, r *http.Request) {
	c, vids, rows, last, good := s.channelData(w, r)
	if !good {
		return
	}
	days := queryInt(r, "days", 90)
	if days < 28 || days > 365 {
		days = 90
	}
	const day = "2006-01-02"
	end, err := time.Parse(day, last)
	if err != nil {
		fail(w, err)
		return
	}
	start := end.AddDate(0, 0, -(days - 1))
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	tok, err := s.syncer().Token(ctx, c.ChannelID)
	if err != nil {
		fail(w, err)
		return
	}
	ages, err := youtube.AudienceAgeGender(ctx, tok, start, end)
	if err != nil {
		fail(w, err)
		return
	}
	countries, err := youtube.AudienceCountries(ctx, tok, start, end, 0)
	if err != nil {
		fail(w, err)
		return
	}
	byVideo := map[string][]model.VideoDay{}
	for _, d := range rows {
		byVideo[d.VideoID] = append(byVideo[d.VideoID], d)
	}
	from := start.Format(day)
	chRows := s.channelRows(r.Context(), c.ChannelID, end)
	set := s.Settings.Get()
	html, err := report.RenderMediaKit(report.MediaKitData{Creator: c, Videos: vids, Days: days,
		Summary:   insights.MergeChannel(insights.Summarize(chRows, from, last, days), insights.Summarize(rows, from, last, days), len(chRows) > 0),
		Top:       report.TopVideos(vids, byVideo, from, last, 3, false),
		AgeGender: ages, Countries: countries, Agency: set.AgencyName, Email: set.AgencyEmail, Website: set.AgencyWebsite, Lang: reportLang(r, c)})
	if err != nil {
		fail(w, err)
		return
	}
	s.sendReport(w, r, html, "media-kit-"+c.ChannelID)
}
