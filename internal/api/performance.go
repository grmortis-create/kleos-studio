package api

import (
	"context"
	"io"
	"net/http"
	"sort"
	"time"

	"kleos/internal/insights"
	"kleos/internal/jobs"
	"kleos/internal/model"
	"kleos/internal/store"
	"kleos/internal/youtube"
)

// Real performance data from the owner's YouTube Analytics. ViewForge scores are
// ViewForge's own; the numbers below are YouTube's, for one channel at a time.

func (s *Server) syncer() *insights.Syncer {
	return &insights.Syncer{Store: s.Store, Settings: s.Settings}
}

// StartAnalyticsSync starts a sync job for one connected channel.
func (s *Server) StartAnalyticsSync(channelID, title, user string) model.Job {
	return s.Jobs.Start("analytics", "YouTube Analytics · "+title, model.Job{CreatedBy: user}, func(ctx context.Context, ctl *jobs.Ctl) (any, error) {
		res, err := s.syncer().SyncChannel(ctx, channelID, ctl.Progress)
		if err != nil {
			return nil, err
		}
		if c, err := s.Store.GetCreatorByChannel(context.Background(), channelID); err == nil {
			s.Hub.Publish(jobs.Event{Type: "creator", Data: map[string]any{"id": c.ID}})
			s.refreshCreatorLink(c.ID)
		}
		return res, nil
	})
}

// syncAfterAudit reads fresh analytics when the audited channel is connected.
// A channel whose last sync failed waits for the daily sync or a new sign-in.
func (s *Server) syncAfterAudit(ctx context.Context, c *model.Creator, user string) {
	a, err := s.Store.GetYouTubeAccount(ctx, c.ChannelID)
	if err != nil || !youtube.HasAnalyticsScope(a.Scopes) || a.SyncError != "" {
		return
	}
	if a.SyncedAt == nil || time.Since(*a.SyncedAt) > 3*time.Hour {
		s.StartAnalyticsSync(a.ChannelID, a.ChannelName, user)
	}
}

func (s *Server) performanceSync(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ChannelID string `json:"channelId"`
	}
	_ = decode(r, &in)
	accs, err := s.Store.ListYouTubeAccounts(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	var started []model.Job
	for _, a := range accs {
		if in.ChannelID != "" && a.ChannelID != in.ChannelID {
			continue
		}
		if !youtube.HasAnalyticsScope(a.Scopes) {
			if in.ChannelID != "" {
				writeErr(w, http.StatusBadRequest, "%v", insights.ErrNoAnalytics)
				return
			}
			continue
		}
		started = append(started, s.StartAnalyticsSync(a.ChannelID, a.ChannelName, userName(r)))
	}
	if len(started) == 0 {
		writeErr(w, http.StatusBadRequest, "no channel is connected with the analytics permission - connect one in Settings → Publishing")
		return
	}
	ok(w, map[string]any{"jobs": started})
}

// perfAccount describes the connection of a channel for the UI.
type perfAccount struct {
	Connected     bool       `json:"connected"`
	Analytics     bool       `json:"analytics"`
	ChannelName   string     `json:"channelName,omitempty"`
	SyncedAt      *time.Time `json:"syncedAt,omitempty"`
	SyncedThrough string     `json:"syncedThrough,omitempty"`
	SyncError     string     `json:"syncError,omitempty"`
	ReachReady    bool       `json:"reachReady"`
}

func (s *Server) perfAccountOf(ctx context.Context, channelID string) perfAccount {
	a, err := s.Store.GetYouTubeAccount(ctx, channelID)
	if err != nil {
		return perfAccount{}
	}
	return perfAccount{Connected: true, Analytics: youtube.HasAnalyticsScope(a.Scopes), ChannelName: a.ChannelName,
		SyncedAt: a.SyncedAt, SyncedThrough: a.SyncedThrough, SyncError: a.SyncError, ReachReady: a.ReachReportedAt != ""}
}

type perfVideo struct {
	VideoID     string           `json:"videoId"`
	Title       string           `json:"title"`
	Thumbnail   string           `json:"thumbnail"`
	IsShort     bool             `json:"isShort"`
	PublishedAt time.Time        `json:"publishedAt"`
	Overall     float64          `json:"overall"`
	TitleScore  float64          `json:"titleScore"`
	ThumbScore  float64          `json:"thumbScore"`
	Period      insights.Summary `json:"period"`
	Stayed      *float64         `json:"stayed,omitempty"` // "Stayed to watch" from a Studio export
}

func (s *Server) creatorPerformance(w http.ResponseWriter, r *http.Request) {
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
	acc := s.perfAccountOf(r.Context(), c.ChannelID)
	resp := map[string]any{"account": acc}
	if !acc.Connected || !acc.Analytics {
		ok(w, resp)
		return
	}
	window := queryInt(r, "days", 28)
	if window < 7 || window > 120 {
		window = 28
	}
	vids, err := s.Store.ListVideos(r.Context(), store.VideoFilter{CreatorID: c.ID})
	if err != nil {
		fail(w, err)
		return
	}
	ids := make([]string, 0, len(vids))
	for _, v := range vids {
		ids = append(ids, v.ID)
	}
	rows, err := s.Store.VideoDays(r.Context(), ids, "", "")
	if err != nil {
		fail(w, err)
		return
	}
	last := insights.LastDay(rows)
	resp["lastDay"] = last
	if last == "" {
		ok(w, resp)
		return
	}
	end, _ := time.Parse("2006-01-02", last)
	from := end.AddDate(0, 0, -window+1).Format("2006-01-02")
	prevTo := end.AddDate(0, 0, -window).Format("2006-01-02")
	prevFrom := end.AddDate(0, 0, -2*window+1).Format("2006-01-02")
	resp["window"] = window
	chRows := s.channelRows(r.Context(), c.ChannelID, end)
	resp["current"] = insights.MergeChannel(insights.Summarize(chRows, from, last, window), insights.Summarize(rows, from, last, window), len(chRows) > 0)
	resp["previous"] = insights.MergeChannel(insights.Summarize(chRows, prevFrom, prevTo, window), insights.Summarize(rows, prevFrom, prevTo, window), len(chRows) > 0)
	resp["series"] = insights.SeriesWithChannel(chRows, rows, end.AddDate(0, 0, -89).Format("2006-01-02"), last)

	byVideo := map[string][]model.VideoDay{}
	for _, d := range rows {
		byVideo[d.VideoID] = append(byVideo[d.VideoID], d)
	}
	stats, err := s.Store.StudioStats(r.Context(), append([]string{c.ChannelID}, ids...))
	if err != nil {
		fail(w, err)
		return
	}
	if t, ok := stats[c.ChannelID]; ok {
		resp["stayed"] = t
	}
	out := []perfVideo{}
	for _, v := range vids {
		vr := byVideo[v.ID]
		if len(vr) == 0 {
			continue
		}
		pv := perfVideo{VideoID: v.ID, Title: v.Title, Thumbnail: v.ThumbnailURL, IsShort: v.IsShort, PublishedAt: v.PublishedAt,
			Period: insights.Summarize(vr, from, last, window)}
		if st, ok := stats[v.ID]; ok {
			pv.Stayed = &st.Stayed
		}
		if v.Scores != nil {
			pv.Overall, pv.TitleScore, pv.ThumbScore = v.Scores.Overall, v.Scores.Title.Score, v.Scores.Thumbnail.Score
		}
		out = append(out, pv)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Period.Views > out[j].Period.Views })
	resp["videos"] = out
	resp["changes"] = s.changeResults(r.Context(), c.ID, "", byVideo, last)
	ok(w, resp)
}

// changeResults measures the applied changes (7 and 28 days).
func (s *Server) changeResults(ctx context.Context, creatorID int64, videoID string, byVideo map[string][]model.VideoDay, last string) []map[string]any {
	changes, err := s.Store.ListChanges(ctx, videoID, creatorID, 100)
	if err != nil {
		return nil
	}
	out := []map[string]any{}
	for _, ch := range changes {
		rows := byVideo[ch.VideoID]
		if len(rows) == 0 {
			continue
		}
		out = append(out, map[string]any{
			"change":   ch,
			"week":     insights.Compare(rows, ch, 7, last),
			"month":    insights.Compare(rows, ch, 28, last),
			"oldValue": trimRunes(ch.OldValue, 200),
			"newValue": trimRunes(ch.NewValue, 200),
		})
	}
	return out
}

func (s *Server) videoPerformance(w http.ResponseWriter, r *http.Request) {
	v, err := s.Store.GetVideo(r.Context(), r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	acc := s.perfAccountOf(r.Context(), v.ChannelID)
	resp := map[string]any{"account": acc}
	if !acc.Connected || !acc.Analytics {
		ok(w, resp)
		return
	}
	rows, err := s.Store.VideoDays(r.Context(), []string{v.ID}, "", "")
	if err != nil {
		fail(w, err)
		return
	}
	if st, err := s.Store.StudioStats(r.Context(), []string{v.ID}); err == nil {
		if t, ok := st[v.ID]; ok {
			resp["stayed"] = t
		}
	}
	last := insights.LastDay(rows)
	resp["lastDay"] = last
	if last != "" {
		end, _ := time.Parse("2006-01-02", last)
		resp["series"] = insights.Series(rows, "", last)
		resp["week"] = insights.Summarize(rows, end.AddDate(0, 0, -6).Format("2006-01-02"), last, 7)
		resp["month"] = insights.Summarize(rows, end.AddDate(0, 0, -27).Format("2006-01-02"), last, 28)
		resp["lifetime"] = insights.Summarize(rows, "", last, 0)
		resp["changes"] = s.changeResults(r.Context(), 0, v.ID, map[string][]model.VideoDay{v.ID: rows}, last)
	}
	if r.URL.Query().Get("retention") == "1" {
		ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
		defer cancel()
		tok, err := s.syncer().Token(ctx, v.ChannelID)
		if err == nil {
			start := v.PublishedAt
			if start.IsZero() {
				start = time.Now().AddDate(-1, 0, 0)
			}
			pts, rerr := youtube.Retention(ctx, tok, v.ID, start, time.Now().AddDate(0, 0, -2))
			if rerr == nil {
				resp["retention"] = pts
			} else {
				resp["retentionError"] = rerr.Error()
			}
		} else {
			resp["retentionError"] = err.Error()
		}
	}
	ok(w, resp)
}

func (s *Server) performanceStatus(w http.ResponseWriter, r *http.Request) {
	accs, err := s.Store.ListYouTubeAccounts(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	out := []map[string]any{}
	for _, a := range accs {
		item := map[string]any{"account": a, "analytics": youtube.HasAnalyticsScope(a.Scopes)}
		if c, err := s.Store.GetCreatorByChannel(r.Context(), a.ChannelID); err == nil {
			item["creatorId"] = c.ID
		}
		out = append(out, item)
	}
	ok(w, out)
}

// studioStatsImport stores "Stayed to watch" from a YouTube Studio export
// (body: the .zip or .csv). It keeps only videos of this creator.
func (s *Server) studioStatsImport(w http.ResponseWriter, r *http.Request) {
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
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 20<<20))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "could not read the file (max 20 MB): %v", err)
		return
	}
	rows, err := insights.ParseStudioExport(data, time.Now().UTC())
	if err != nil {
		fail(w, err)
		return
	}
	vids, err := s.Store.ListVideos(r.Context(), store.VideoFilter{CreatorID: c.ID})
	if err != nil {
		fail(w, err)
		return
	}
	mine := make(map[string]bool, len(vids))
	for _, v := range vids {
		mine[v.ID] = true
	}
	keep, skipped := []model.StudioStat{}, 0
	var total *model.StudioStat
	for _, x := range rows {
		switch {
		case x.ID == "Total":
			x.ID = c.ChannelID
			total = &x
		case mine[x.ID]:
			keep = append(keep, x)
		default:
			skipped++
		}
	}
	if len(keep) == 0 {
		writeErr(w, http.StatusBadRequest, "none of the videos in this file belong to %s", c.Title)
		return
	}
	n := len(keep)
	if total != nil {
		keep = append(keep, *total)
	}
	if err := s.Store.SaveStudioStats(r.Context(), keep); err != nil {
		fail(w, err)
		return
	}
	ok(w, map[string]any{"videos": n, "skipped": skipped})
}
