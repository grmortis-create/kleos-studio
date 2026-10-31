package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"kleos/internal/model"
)

// ---------------------------------------------------------------------------
// suggestions
// ---------------------------------------------------------------------------

// SaveSuggestion inserts or updates a suggestion.
func (s *Store) SaveSuggestion(ctx context.Context, sg *model.Suggestion) error {
	if sg.CreatedAt.IsZero() {
		sg.CreatedAt = time.Now().UTC()
	}
	if sg.Status == "" {
		sg.Status = model.SugDraft
	}
	if sg.ID == 0 {
		res, err := s.db.ExecContext(ctx, `INSERT INTO suggestions(creator_id, video_id, task, provider, model, status, batch_id, score_after, created_at, data)
			VALUES (?,?,?,?,?,?,?,?,?, '{}')`, sg.CreatorID, sg.VideoID, sg.Task, sg.Provider, sg.Model, sg.Status, sg.BatchID, sg.ScoreAfter, ts(sg.CreatedAt))
		if err != nil {
			return err
		}
		sg.ID, _ = res.LastInsertId()
	}
	_, err := s.db.ExecContext(ctx, `UPDATE suggestions SET creator_id=?, video_id=?, task=?, provider=?, model=?, status=?, batch_id=?, score_after=?, data=? WHERE id=?`,
		sg.CreatorID, sg.VideoID, sg.Task, sg.Provider, sg.Model, sg.Status, sg.BatchID, sg.ScoreAfter, mustJSON(sg), sg.ID)
	return err
}

// GetSuggestion loads one suggestion.
func (s *Store) GetSuggestion(ctx context.Context, id int64) (*model.Suggestion, error) {
	var data string
	err := s.db.QueryRowContext(ctx, "SELECT data FROM suggestions WHERE id = ?", id).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var sg model.Suggestion
	if err := json.Unmarshal([]byte(data), &sg); err != nil {
		return nil, err
	}
	sg.ID = id
	return &sg, nil
}

// SuggestionFilter selects suggestions.
type SuggestionFilter struct {
	VideoID   string
	CreatorID int64
	BatchID   string
	Task      string
	Status    string
	Limit     int
}

// ListSuggestions returns suggestions, newest first.
func (s *Store) ListSuggestions(ctx context.Context, f SuggestionFilter) ([]model.Suggestion, error) {
	var where []string
	var args []any
	if f.VideoID != "" {
		where = append(where, "video_id = ?")
		args = append(args, f.VideoID)
	}
	if f.CreatorID != 0 {
		where = append(where, "creator_id = ?")
		args = append(args, f.CreatorID)
	}
	if f.BatchID != "" {
		where = append(where, "batch_id = ?")
		args = append(args, f.BatchID)
	}
	if f.Task != "" {
		where = append(where, "task = ?")
		args = append(args, f.Task)
	}
	if f.Status != "" {
		where = append(where, "status = ?")
		args = append(args, f.Status)
	}
	q := "SELECT id, data FROM suggestions"
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += " ORDER BY created_at DESC, id DESC"
	limit := f.Limit
	if limit <= 0 {
		limit = 200
	}
	q += fmt.Sprintf(" LIMIT %d", limit)
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Suggestion{}
	for rows.Next() {
		var id int64
		var data string
		if err := rows.Scan(&id, &data); err != nil {
			return nil, err
		}
		var sg model.Suggestion
		if json.Unmarshal([]byte(data), &sg) == nil {
			sg.ID = id
			out = append(out, sg)
		}
	}
	return out, rows.Err()
}

// DeleteSuggestion removes a suggestion.
func (s *Store) DeleteSuggestion(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM suggestions WHERE id = ?", id)
	return err
}

// ArenaRow is the leaderboard of providers/models by our rubric score.
type ArenaRow struct {
	Provider   string  `json:"provider"`
	Model      string  `json:"model"`
	Task       string  `json:"task"`
	Runs       int     `json:"runs"`
	AvgScore   float64 `json:"avgScore"`
	AvgLift    float64 `json:"avgLift"` // avg (after - before)
	Wins       int     `json:"wins"`    // best score within its batch
	Approved   int     `json:"approved"`
	Applied    int     `json:"applied"`
	Rejected   int     `json:"rejected"`
	ThumbsUp   int     `json:"thumbsUp"`
	AvgCost    float64 `json:"avgCost"`
	AvgLatency float64 `json:"avgLatencyMs"`
}

// Arena computes the provider leaderboard from suggestions.
func (s *Store) Arena(ctx context.Context, task string) ([]ArenaRow, error) {
	q := `WITH base AS (
	  SELECT provider, model, task, batch_id, score_after,
	    json_extract(data,'$.scoreBefore') AS before, status,
	    json_extract(data,'$.rating') AS rating,
	    json_extract(data,'$.costUsd') AS cost,
	    json_extract(data,'$.latencyMs') AS latency
	  FROM suggestions WHERE provider != '' AND task NOT IN ('outreach','channel_strategy','judge')`
	args := []any{}
	if task != "" {
		q += " AND task = ?"
		args = append(args, task)
	}
	q += `), best AS (
	  SELECT batch_id, MAX(score_after) AS top FROM base WHERE batch_id != '' GROUP BY batch_id HAVING COUNT(*) > 1
	)
	SELECT b.provider, b.model, b.task, COUNT(*), AVG(b.score_after), AVG(b.score_after - COALESCE(b.before,0)),
	  SUM(CASE WHEN best.top IS NOT NULL AND b.score_after >= best.top THEN 1 ELSE 0 END),
	  SUM(CASE WHEN b.status='approved' THEN 1 ELSE 0 END),
	  SUM(CASE WHEN b.status='applied' THEN 1 ELSE 0 END),
	  SUM(CASE WHEN b.status='rejected' THEN 1 ELSE 0 END),
	  SUM(CASE WHEN b.rating > 0 THEN 1 ELSE 0 END),
	  AVG(COALESCE(b.cost,0)), AVG(COALESCE(b.latency,0))
	FROM base b LEFT JOIN best ON best.batch_id = b.batch_id
	GROUP BY b.provider, b.model, b.task ORDER BY AVG(b.score_after) DESC`
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ArenaRow{}
	for rows.Next() {
		var r ArenaRow
		if err := rows.Scan(&r.Provider, &r.Model, &r.Task, &r.Runs, &r.AvgScore, &r.AvgLift, &r.Wins,
			&r.Approved, &r.Applied, &r.Rejected, &r.ThumbsUp, &r.AvgCost, &r.AvgLatency); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------------------
// AI provider configs & usage (implements ai.Store)
// ---------------------------------------------------------------------------

// LoadProviderConfigs returns all stored provider configs with secrets decrypted.
func (s *Store) LoadProviderConfigs() (map[string]model.AIProviderConfig, error) {
	rows, err := s.db.Query("SELECT id, data FROM ai_providers")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]model.AIProviderConfig{}
	for rows.Next() {
		var id, data string
		if err := rows.Scan(&id, &data); err != nil {
			return nil, err
		}
		var cfg model.AIProviderConfig
		if json.Unmarshal([]byte(data), &cfg) == nil {
			cfg.ID = id
			cfg.APIKey = s.Unseal(cfg.APIKey)
			out[id] = cfg
		}
	}
	return out, rows.Err()
}

// ProviderConfig returns one config (zero value if missing).
func (s *Store) ProviderConfig(id string) model.AIProviderConfig {
	all, err := s.LoadProviderConfigs()
	if err != nil {
		return model.AIProviderConfig{ID: id}
	}
	cfg, ok := all[id]
	if !ok {
		return model.AIProviderConfig{ID: id}
	}
	return cfg
}

// SaveProviderConfig stores a provider config (the key is encrypted).
func (s *Store) SaveProviderConfig(cfg model.AIProviderConfig) error {
	cfg.APIKey = s.Seal(cfg.APIKey)
	_, err := s.db.Exec(`INSERT INTO ai_providers(id, data) VALUES (?, ?)
		ON CONFLICT(id) DO UPDATE SET data = excluded.data`, cfg.ID, mustJSON(cfg))
	return err
}

// RecordUsage stores an AI usage event.
func (s *Store) RecordUsage(ev model.AIUsageEvent) error {
	if ev.At.IsZero() {
		ev.At = time.Now().UTC()
	}
	_, err := s.db.Exec(`INSERT INTO ai_usage(at, provider, model, task, mode, in_tokens, out_tokens, cost, latency_ms, ok, error, user)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`, ts(ev.At), ev.Provider, ev.Model, ev.Task, ev.Mode, ev.InTokens, ev.OutTokens,
		ev.CostUSD, ev.LatencyMs, boolInt(ev.OK), ev.Error, ev.User)
	return err
}

// UsageRow aggregates usage per provider and model.
type UsageRow struct {
	Provider   string  `json:"provider"`
	Model      string  `json:"model"`
	Calls      int     `json:"calls"`
	Errors     int     `json:"errors"`
	InTokens   int64   `json:"inTokens"`
	OutTokens  int64   `json:"outTokens"`
	CostUSD    float64 `json:"costUsd"`
	AvgLatency float64 `json:"avgLatencyMs"`
}

// UsageDay is one day of usage per provider.
type UsageDay struct {
	Day      string  `json:"day"`
	Provider string  `json:"provider"`
	Calls    int     `json:"calls"`
	CostUSD  float64 `json:"costUsd"`
}

// UsageSummary returns usage since a time.
func (s *Store) UsageSummary(ctx context.Context, since time.Time) ([]UsageRow, []UsageDay, []model.AIUsageEvent, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT provider, model, COUNT(*), SUM(1-ok), SUM(in_tokens), SUM(out_tokens), SUM(cost), AVG(latency_ms)
		FROM ai_usage WHERE at >= ? GROUP BY provider, model ORDER BY COUNT(*) DESC`, ts(since))
	if err != nil {
		return nil, nil, nil, err
	}
	agg := []UsageRow{}
	for rows.Next() {
		var r UsageRow
		if err := rows.Scan(&r.Provider, &r.Model, &r.Calls, &r.Errors, &r.InTokens, &r.OutTokens, &r.CostUSD, &r.AvgLatency); err != nil {
			rows.Close()
			return nil, nil, nil, err
		}
		agg = append(agg, r)
	}
	rows.Close()

	drows, err := s.db.QueryContext(ctx, `SELECT substr(at,1,10) AS day, provider, COUNT(*), SUM(cost)
		FROM ai_usage WHERE at >= ? GROUP BY day, provider ORDER BY day`, ts(since))
	if err != nil {
		return nil, nil, nil, err
	}
	days := []UsageDay{}
	for drows.Next() {
		var d UsageDay
		if err := drows.Scan(&d.Day, &d.Provider, &d.Calls, &d.CostUSD); err != nil {
			drows.Close()
			return nil, nil, nil, err
		}
		days = append(days, d)
	}
	drows.Close()

	rrows, err := s.db.QueryContext(ctx, `SELECT id, at, provider, model, task, mode, in_tokens, out_tokens, cost, latency_ms, ok, error, user
		FROM ai_usage ORDER BY id DESC LIMIT 50`)
	if err != nil {
		return nil, nil, nil, err
	}
	defer rrows.Close()
	recent := []model.AIUsageEvent{}
	for rrows.Next() {
		var e model.AIUsageEvent
		var at string
		var ok int
		if err := rrows.Scan(&e.ID, &at, &e.Provider, &e.Model, &e.Task, &e.Mode, &e.InTokens, &e.OutTokens, &e.CostUSD, &e.LatencyMs, &ok, &e.Error, &e.User); err != nil {
			return nil, nil, nil, err
		}
		e.At = parseTS(at)
		e.OK = ok == 1
		recent = append(recent, e)
	}
	return agg, days, recent, rrows.Err()
}

// ---------------------------------------------------------------------------
// jobs
// ---------------------------------------------------------------------------

// SaveJob upserts a job.
func (s *Store) SaveJob(ctx context.Context, j *model.Job) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO jobs(id, type, status, created_at, data) VALUES (?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET status = excluded.status, data = excluded.data`,
		j.ID, j.Type, j.Status, ts(j.CreatedAt), mustJSON(j))
	return err
}

// ListJobs returns the newest jobs.
func (s *Store) ListJobs(ctx context.Context, limit int) ([]model.Job, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx, "SELECT data FROM jobs ORDER BY created_at DESC LIMIT ?", limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Job{}
	for rows.Next() {
		var data string
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		var j model.Job
		if json.Unmarshal([]byte(data), &j) == nil {
			out = append(out, j)
		}
	}
	return out, rows.Err()
}

// GetJob loads a job.
func (s *Store) GetJob(ctx context.Context, id string) (*model.Job, error) {
	var data string
	err := s.db.QueryRowContext(ctx, "SELECT data FROM jobs WHERE id = ?", id).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var j model.Job
	return &j, json.Unmarshal([]byte(data), &j)
}

// FailStaleJobs marks jobs that were running when the app stopped as errors.
func (s *Store) FailStaleJobs(ctx context.Context) error {
	jobs, err := s.ListJobs(ctx, 500)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	for i := range jobs {
		j := &jobs[i]
		if j.Status == model.JobRunning || j.Status == model.JobQueued {
			j.Status = model.JobError
			j.Error = "interrupted: the studio was restarted"
			j.FinishedAt = &now
			if err := s.SaveJob(ctx, j); err != nil {
				return err
			}
		}
	}
	_, err = s.db.ExecContext(ctx, "DELETE FROM jobs WHERE created_at < ?", ts(now.AddDate(0, 0, -30)))
	return err
}

// ---------------------------------------------------------------------------
// activity
// ---------------------------------------------------------------------------

// AddActivity appends to the activity feed and returns the stored row.
func (s *Store) AddActivity(ctx context.Context, a model.Activity) (model.Activity, error) {
	if a.At.IsZero() {
		a.At = time.Now().UTC()
	}
	res, err := s.db.ExecContext(ctx, "INSERT INTO activity(at, user, kind, message, creator_id, video_id) VALUES (?,?,?,?,?,?)",
		ts(a.At), a.User, a.Kind, a.Message, a.CreatorID, a.VideoID)
	if err != nil {
		return a, err
	}
	a.ID, _ = res.LastInsertId()
	return a, nil
}

// ListActivity returns the newest activity (optionally of one creator).
func (s *Store) ListActivity(ctx context.Context, creatorID int64, limit int) ([]model.Activity, error) {
	if limit <= 0 {
		limit = 50
	}
	q := "SELECT id, at, user, kind, message, creator_id, video_id FROM activity"
	args := []any{}
	if creatorID != 0 {
		q += " WHERE creator_id = ?"
		args = append(args, creatorID)
	}
	q += " ORDER BY id DESC LIMIT ?"
	args = append(args, limit)
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Activity{}
	for rows.Next() {
		var a model.Activity
		var at string
		if err := rows.Scan(&a.ID, &at, &a.User, &a.Kind, &a.Message, &a.CreatorID, &a.VideoID); err != nil {
			return nil, err
		}
		a.At = parseTS(at)
		out = append(out, a)
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------------------
// discovery runs
// ---------------------------------------------------------------------------

// SaveDiscoveryRun upserts a run.
func (s *Store) SaveDiscoveryRun(ctx context.Context, r *model.DiscoveryRun) error {
	if r.CreatedAt.IsZero() {
		r.CreatedAt = time.Now().UTC()
	}
	if r.CreatorIDs == nil {
		r.CreatorIDs = []int64{}
	}
	if r.ID == 0 {
		res, err := s.db.ExecContext(ctx, "INSERT INTO discovery_runs(created_at, status, data) VALUES (?,?, '{}')", ts(r.CreatedAt), r.Status)
		if err != nil {
			return err
		}
		r.ID, _ = res.LastInsertId()
	}
	_, err := s.db.ExecContext(ctx, "UPDATE discovery_runs SET status = ?, data = ? WHERE id = ?", r.Status, mustJSON(r), r.ID)
	return err
}

// ListDiscoveryRuns returns runs, newest first.
func (s *Store) ListDiscoveryRuns(ctx context.Context, limit int) ([]model.DiscoveryRun, error) {
	if limit <= 0 {
		limit = 30
	}
	rows, err := s.db.QueryContext(ctx, "SELECT id, data FROM discovery_runs ORDER BY id DESC LIMIT ?", limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.DiscoveryRun{}
	for rows.Next() {
		var id int64
		var data string
		if err := rows.Scan(&id, &data); err != nil {
			return nil, err
		}
		var r model.DiscoveryRun
		if json.Unmarshal([]byte(data), &r) == nil {
			r.ID = id
			out = append(out, r)
		}
	}
	return out, rows.Err()
}

// GetDiscoveryRun loads a run.
func (s *Store) GetDiscoveryRun(ctx context.Context, id int64) (*model.DiscoveryRun, error) {
	var data string
	err := s.db.QueryRowContext(ctx, "SELECT data FROM discovery_runs WHERE id = ?", id).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var r model.DiscoveryRun
	if err := json.Unmarshal([]byte(data), &r); err != nil {
		return nil, err
	}
	r.ID = id
	return &r, nil
}

// ---------------------------------------------------------------------------
// link health cache
// ---------------------------------------------------------------------------

// SaveLinkHealth stores link check results.
func (s *Store) SaveLinkHealth(ctx context.Context, m map[string]model.LinkHealth) error {
	if len(m) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for url, h := range m {
		if h.CheckedAt.IsZero() {
			h.CheckedAt = time.Now().UTC()
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO link_health(url, checked_at, data) VALUES (?,?,?)
			ON CONFLICT(url) DO UPDATE SET checked_at = excluded.checked_at, data = excluded.data`, url, ts(h.CheckedAt), mustJSON(h)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// LinkHealth returns cached results for urls checked after since.
func (s *Store) LinkHealth(ctx context.Context, urls []string, since time.Time) (map[string]model.LinkHealth, error) {
	out := map[string]model.LinkHealth{}
	for start := 0; start < len(urls); start += 400 {
		end := start + 400
		if end > len(urls) {
			end = len(urls)
		}
		chunk := urls[start:end]
		ph := strings.TrimSuffix(strings.Repeat("?,", len(chunk)), ",")
		args := []any{ts(since)}
		for _, u := range chunk {
			args = append(args, u)
		}
		rows, err := s.db.QueryContext(ctx, "SELECT url, data FROM link_health WHERE checked_at >= ? AND url IN ("+ph+")", args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var url, data string
			if err := rows.Scan(&url, &data); err != nil {
				rows.Close()
				return nil, err
			}
			var h model.LinkHealth
			if json.Unmarshal([]byte(data), &h) == nil {
				out[url] = h
			}
		}
		rows.Close()
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// YouTube accounts (OAuth), change history, clip jobs
// ---------------------------------------------------------------------------

// SaveYouTubeAccount stores a connected account with its (encrypted) token JSON.
func (s *Store) SaveYouTubeAccount(ctx context.Context, a *model.YouTubeAccount, tokenJSON string) error {
	if a.ConnectedAt.IsZero() {
		a.ConnectedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO yt_accounts(channel_id, data, token) VALUES (?,?,?)
		ON CONFLICT(channel_id) DO UPDATE SET data = excluded.data, token = excluded.token`,
		a.ChannelID, mustJSON(a), s.Seal(tokenJSON))
	if err != nil {
		return err
	}
	return s.db.QueryRowContext(ctx, "SELECT id FROM yt_accounts WHERE channel_id = ?", a.ChannelID).Scan(&a.ID)
}

// ListYouTubeAccounts returns connected accounts (without tokens).
func (s *Store) ListYouTubeAccounts(ctx context.Context) ([]model.YouTubeAccount, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, data FROM yt_accounts ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.YouTubeAccount{}
	for rows.Next() {
		var id int64
		var data string
		if err := rows.Scan(&id, &data); err != nil {
			return nil, err
		}
		var a model.YouTubeAccount
		if json.Unmarshal([]byte(data), &a) == nil {
			a.ID = id
			out = append(out, a)
		}
	}
	return out, rows.Err()
}

// YouTubeToken returns the decrypted token JSON for a channel.
func (s *Store) YouTubeToken(ctx context.Context, channelID string) (string, error) {
	var tok string
	err := s.db.QueryRowContext(ctx, "SELECT token FROM yt_accounts WHERE channel_id = ?", channelID).Scan(&tok)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	return s.Unseal(tok), nil
}

// UpdateYouTubeToken replaces the stored token of a channel.
func (s *Store) UpdateYouTubeToken(ctx context.Context, channelID, tokenJSON string) error {
	_, err := s.db.ExecContext(ctx, "UPDATE yt_accounts SET token = ? WHERE channel_id = ?", s.Seal(tokenJSON), channelID)
	return err
}

// DeleteYouTubeAccount disconnects an account.
func (s *Store) DeleteYouTubeAccount(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM yt_accounts WHERE id = ?", id)
	return err
}

// AddChange records an applied edit.
func (s *Store) AddChange(ctx context.Context, c *model.Change) error {
	if c.At.IsZero() {
		c.At = time.Now().UTC()
	}
	res, err := s.db.ExecContext(ctx, "INSERT INTO changes(video_id, creator_id, at, data) VALUES (?,?,?, '{}')", c.VideoID, c.CreatorID, ts(c.At))
	if err != nil {
		return err
	}
	c.ID, _ = res.LastInsertId()
	_, err = s.db.ExecContext(ctx, "UPDATE changes SET data = ? WHERE id = ?", mustJSON(c), c.ID)
	return err
}

// ListChanges returns edits of a video (or of a creator when videoID is empty).
func (s *Store) ListChanges(ctx context.Context, videoID string, creatorID int64, limit int) ([]model.Change, error) {
	if limit <= 0 {
		limit = 100
	}
	q := "SELECT id, data FROM changes WHERE "
	var arg any
	if videoID != "" {
		q += "video_id = ?"
		arg = videoID
	} else {
		q += "creator_id = ?"
		arg = creatorID
	}
	q += " ORDER BY id DESC LIMIT ?"
	rows, err := s.db.QueryContext(ctx, q, arg, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Change{}
	for rows.Next() {
		var id int64
		var data string
		if err := rows.Scan(&id, &data); err != nil {
			return nil, err
		}
		var c model.Change
		if json.Unmarshal([]byte(data), &c) == nil {
			c.ID = id
			out = append(out, c)
		}
	}
	return out, rows.Err()
}

// ListRecentChanges returns the newest changes of all creators.
func (s *Store) ListRecentChanges(ctx context.Context, limit int) ([]model.Change, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx, "SELECT id, data FROM changes ORDER BY id DESC LIMIT ?", limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Change{}
	for rows.Next() {
		var id int64
		var data string
		if err := rows.Scan(&id, &data); err != nil {
			return nil, err
		}
		var c model.Change
		if json.Unmarshal([]byte(data), &c) == nil {
			c.ID = id
			out = append(out, c)
		}
	}
	return out, rows.Err()
}

// SaveClipJob upserts a clip job.
func (s *Store) SaveClipJob(ctx context.Context, j *model.ClipJob) error {
	if j.CreatedAt.IsZero() {
		j.CreatedAt = time.Now().UTC()
	}
	j.UpdatedAt = time.Now().UTC()
	if j.Clips == nil {
		j.Clips = []model.Clip{}
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO clip_jobs(id, video_id, creator_id, created_at, data) VALUES (?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET data = excluded.data`, j.ID, j.VideoID, j.CreatorID, ts(j.CreatedAt), mustJSON(j))
	return err
}

// ListClipJobs returns clip jobs, newest first (optionally of one creator).
func (s *Store) ListClipJobs(ctx context.Context, creatorID int64, limit int) ([]model.ClipJob, error) {
	if limit <= 0 {
		limit = 50
	}
	q := "SELECT data FROM clip_jobs"
	args := []any{}
	if creatorID != 0 {
		q += " WHERE creator_id = ?"
		args = append(args, creatorID)
	}
	q += " ORDER BY created_at DESC LIMIT ?"
	args = append(args, limit)
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.ClipJob{}
	for rows.Next() {
		var data string
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		var j model.ClipJob
		if json.Unmarshal([]byte(data), &j) == nil {
			out = append(out, j)
		}
	}
	return out, rows.Err()
}

// GetClipJob loads a clip job.
func (s *Store) GetClipJob(ctx context.Context, id string) (*model.ClipJob, error) {
	var data string
	err := s.db.QueryRowContext(ctx, "SELECT data FROM clip_jobs WHERE id = ?", id).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var j model.ClipJob
	return &j, json.Unmarshal([]byte(data), &j)
}

// ---------------------------------------------------------------------------
// client briefs
// ---------------------------------------------------------------------------

// SaveBrief upserts a brief.
func (s *Store) SaveBrief(ctx context.Context, b *model.Brief) error {
	if b.CreatedAt.IsZero() {
		b.CreatedAt = time.Now().UTC()
	}
	if b.Items == nil {
		b.Items = []model.BriefItem{}
	}
	if b.ID == 0 {
		res, err := s.db.ExecContext(ctx, "INSERT INTO briefs(creator_id, created_at, data) VALUES (?,?, '{}')", b.CreatorID, ts(b.CreatedAt))
		if err != nil {
			return err
		}
		b.ID, _ = res.LastInsertId()
	}
	_, err := s.db.ExecContext(ctx, "UPDATE briefs SET data = ? WHERE id = ?", mustJSON(b), b.ID)
	return err
}

// GetBrief loads a brief.
func (s *Store) GetBrief(ctx context.Context, id int64) (*model.Brief, error) {
	var data string
	err := s.db.QueryRowContext(ctx, "SELECT data FROM briefs WHERE id = ?", id).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var b model.Brief
	if err := json.Unmarshal([]byte(data), &b); err != nil {
		return nil, err
	}
	b.ID = id
	return &b, nil
}

// ListBriefs returns the briefs of a creator, newest first.
func (s *Store) ListBriefs(ctx context.Context, creatorID int64) ([]model.Brief, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, data FROM briefs WHERE creator_id = ? ORDER BY id DESC LIMIT 50", creatorID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Brief{}
	for rows.Next() {
		var id int64
		var data string
		if err := rows.Scan(&id, &data); err != nil {
			return nil, err
		}
		var b model.Brief
		if json.Unmarshal([]byte(data), &b) == nil {
			b.ID = id
			out = append(out, b)
		}
	}
	return out, rows.Err()
}

// DeleteBrief removes a brief.
func (s *Store) DeleteBrief(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM briefs WHERE id = ?", id)
	return err
}
