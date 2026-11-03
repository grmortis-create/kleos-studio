package insights

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"kleos/internal/model"
	"kleos/internal/settings"
	"kleos/internal/store"
	"kleos/internal/youtube"
)

// ErrNoAnalytics: the channel was connected before ViewForge asked for the
// analytics permission, or the owner did not grant it.
var ErrNoAnalytics = errors.New("this channel is connected without the analytics permission - connect it again in Settings → Publishing")

// Syncer reads the real performance data of connected channels.
type Syncer struct {
	Store    *store.Store
	Settings *settings.Manager
}

// Token returns a fresh OAuth token of a connected channel.
func (s *Syncer) Token(ctx context.Context, channelID string) (*youtube.Token, error) {
	raw, err := s.Store.YouTubeToken(ctx, channelID)
	if err != nil {
		return nil, errors.New("this channel is not connected - the channel owner must connect it in Settings → Publishing")
	}
	var tok youtube.Token
	if err := json.Unmarshal([]byte(raw), &tok); err != nil {
		return nil, err
	}
	set := s.Settings.Get()
	app := youtube.OAuthApp{ClientID: set.GoogleClientID, ClientSecret: set.GoogleClientSecret}
	nt, err := app.Refresh(ctx, &tok)
	if err != nil {
		return nil, fmt.Errorf("refresh the Google sign-in: %w", err)
	}
	if nt.AccessToken != tok.AccessToken {
		b, _ := json.Marshal(nt)
		_ = s.Store.UpdateYouTubeToken(ctx, channelID, string(b))
	}
	return nt, nil
}

// SyncResult is what one sync read.
type SyncResult struct {
	ChannelID    string `json:"channelId"`
	Videos       int    `json:"videos"`
	Days         int    `json:"rows"`
	ReachReports int    `json:"reachReports"`
	Through      string `json:"through"`
	Note         string `json:"note,omitempty"`
}

// backfillDays is how far back the first sync reads, also for a video that
// the studio reads for the first time.
const backfillDays = 120

// syncMaxVideos is the most known videos of a channel that one sync reads.
const syncMaxVideos = 1000

// SplitByHistory separates the videos with no YouTube Analytics history yet.
// Impressions alone do not count: they come for all videos of the channel.
func SplitByHistory(ids []string, rows []model.VideoDay) (fresh, known []string) {
	seen := make(map[string]bool, len(ids))
	for _, r := range rows {
		if r.Views != nil {
			seen[r.VideoID] = true
		}
	}
	for _, id := range ids {
		if seen[id] {
			known = append(known, id)
		} else {
			fresh = append(fresh, id)
		}
	}
	return fresh, known
}

// SyncChannel reads the analytics and reach data of one connected channel.
func (s *Syncer) SyncChannel(ctx context.Context, channelID string, progress func(p float64, msg string)) (res SyncResult, err error) {
	if progress == nil {
		progress = func(float64, string) {}
	}
	res.ChannelID = channelID
	acc, err := s.Store.GetYouTubeAccount(ctx, channelID)
	if err != nil {
		return res, err
	}
	defer func() {
		now := time.Now().UTC()
		acc.SyncedAt = &now
		acc.SyncError = ""
		if err != nil {
			acc.SyncError = err.Error()
		}
		_ = s.Store.UpdateYouTubeAccount(context.Background(), acc)
	}()
	if !youtube.HasAnalyticsScope(acc.Scopes) {
		acc.Analytics = false
		return res, ErrNoAnalytics
	}
	acc.Analytics = true
	tok, err := s.Token(ctx, channelID)
	if err != nil {
		return res, err
	}

	// Videos: those ViewForge knows for this channel plus the channel's most viewed.
	progress(0.05, "Finding the channel's videos")
	today := time.Now().UTC().Truncate(24 * time.Hour)
	end := today.AddDate(0, 0, -1)
	ids := map[string]bool{}
	if c, err := s.Store.GetCreatorByChannel(ctx, channelID); err == nil {
		if vs, err := s.Store.ListVideos(ctx, store.VideoFilter{CreatorID: c.ID, Limit: syncMaxVideos}); err == nil {
			for _, v := range vs {
				ids[v.ID] = true
			}
		}
	}
	if top, err := youtube.TopVideos(ctx, tok, today.AddDate(-1, 0, 0), end, 200); err == nil {
		for _, id := range top {
			ids[id] = true
		}
	} else if len(ids) == 0 {
		return res, err
	}
	list := make([]string, 0, len(ids))
	for id := range ids {
		list = append(list, id)
	}
	sort.Strings(list)
	res.Videos = len(list)

	// Daily analytics (re-read the last week: YouTube revises recent days).
	start := today.AddDate(0, 0, -backfillDays)
	if acc.SyncedThrough != "" {
		if t, err := time.Parse(dayLayout, acc.SyncedThrough); err == nil && t.AddDate(0, 0, -7).After(start) {
			start = t.AddDate(0, 0, -7)
		}
	}
	through := acc.SyncedThrough
	old, err := s.Store.VideoDays(ctx, list, "", "")
	if err != nil {
		return res, err
	}
	fresh, known := SplitByHistory(list, old)
	const chunk = 50
	read := func(ids []string, from time.Time, done int) error {
		for i := 0; i < len(ids); i += chunk {
			if err := ctx.Err(); err != nil {
				return err
			}
			part := ids[i:min(i+chunk, len(ids))]
			progress(0.1+0.6*float64(done+i)/float64(len(list)), fmt.Sprintf("Reading YouTube Analytics (%d of %d videos)", done+i, len(list)))
			rows, err := youtube.DailyVideoMetrics(ctx, tok, part, from, end)
			if err != nil {
				return err
			}
			if err := s.Store.UpsertVideoDays(ctx, rows); err != nil {
				return err
			}
			res.Days += len(rows)
			if d := LastDay(rows); d > through {
				through = d
			}
		}
		return nil
	}
	if err := read(known, start, 0); err != nil {
		return res, err
	}
	if err := read(fresh, today.AddDate(0, 0, -backfillDays), len(known)); err != nil {
		return res, err
	}
	acc.SyncedThrough = through
	res.Through = through

	// Impressions and CTR (Reporting API).
	progress(0.75, "Reading impressions and click-through rate")
	if acc.ReachJobID == "" {
		id, err := youtube.EnsureReachJob(ctx, tok)
		if err != nil {
			res.Note = "impressions: " + err.Error()
			return res, nil
		}
		acc.ReachJobID = id
		res.Note = "Impressions and click-through rate appear about 2 days after the first connection (YouTube then adds the 30 days before)."
	}
	reports, err := youtube.ListReports(ctx, tok, acc.ReachJobID, acc.ReachReportedAt)
	if err != nil {
		res.Note = "impressions: " + err.Error()
		return res, nil
	}
	// A corrected report has the same day and a newer createTime: keep the newest.
	newest := map[string]youtube.Report{}
	for _, r := range reports {
		if cur, ok := newest[r.StartTime]; !ok || r.CreateTime > cur.CreateTime {
			newest[r.StartTime] = r
		}
	}
	keys := make([]string, 0, len(newest))
	for k := range newest {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for i, k := range keys {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		r := newest[k]
		progress(0.75+0.24*float64(i)/float64(max(len(keys), 1)), fmt.Sprintf("Reading impressions (%d of %d days)", i+1, len(keys)))
		rows, err := youtube.DownloadReachReport(ctx, tok, r.DownloadURL)
		if err != nil {
			res.Note = "impressions: " + err.Error()
			break
		}
		if err := s.Store.UpsertVideoDays(ctx, rows); err != nil {
			return res, err
		}
		res.ReachReports++
		if r.CreateTime > acc.ReachReportedAt {
			acc.ReachReportedAt = r.CreateTime
		}
	}
	progress(1, fmt.Sprintf("Synced %d videos through %s", res.Videos, through))
	return res, nil
}

// Due returns the connected channels whose data is older than maxAge.
func (s *Syncer) Due(ctx context.Context, maxAge time.Duration) []model.YouTubeAccount {
	accs, err := s.Store.ListYouTubeAccounts(ctx)
	if err != nil {
		return nil
	}
	var out []model.YouTubeAccount
	for _, a := range accs {
		if !youtube.HasAnalyticsScope(a.Scopes) {
			continue
		}
		if a.SyncedAt == nil || time.Since(*a.SyncedAt) > maxAge {
			out = append(out, a)
		}
	}
	return out
}
