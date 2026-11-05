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

// CreatorFilter selects creators.
type CreatorFilter struct {
	Tracked  *bool  // nil = all
	Status   string // pipeline status
	Source   string
	Query    string // title / handle / channel id contains
	Category string
	Sort     string // overall | -overall | subs | -subs | opportunity | updated | title | created
	Limit    int
	Offset   int
}

func normalizeCreator(c *model.Creator) {
	if c.Keywords == nil {
		c.Keywords = []string{}
	}
	if c.Links == nil {
		c.Links = []model.SocialLink{}
	}
	if c.Emails == nil {
		c.Emails = []string{}
	}
	if c.Labels == nil {
		c.Labels = []string{}
	}
	if c.Socials == nil {
		c.Socials = model.SocialProfile{}
	}
	if c.Scores.TopIssues == nil {
		c.Scores.TopIssues = []model.IssueAgg{}
	}
	if len(c.Scores.Distribution) != 10 {
		c.Scores.Distribution = make([]int, 10)
	}
	if c.Scores.ChannelElement.Checks == nil {
		c.Scores.ChannelElement.Checks = []model.Check{}
	}
	if c.Status == "" {
		c.Status = model.StatusLead
	}
	if c.Source == "" {
		c.Source = "manual"
	}
	if c.Goals.Priority == "" {
		c.Goals.Priority = "normal"
	}
}

// SaveCreator inserts or updates a creator (matched by ID, else by ChannelID).
func (s *Store) SaveCreator(ctx context.Context, c *model.Creator) error {
	normalizeCreator(c)
	now := time.Now().UTC()
	if c.CreatedAt.IsZero() {
		c.CreatedAt = now
	}
	c.UpdatedAt = now
	if c.ID == 0 {
		var id int64
		err := s.db.QueryRowContext(ctx, "SELECT id FROM creators WHERE channel_id = ?", c.ChannelID).Scan(&id)
		if err == nil {
			c.ID = id
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}
	if c.ID == 0 {
		res, err := s.db.ExecContext(ctx, `INSERT INTO creators
			(channel_id, title, tracked, status, source, category, subscribers, overall, opportunity, greek_ratio, owner_id, created_at, updated_at, data)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?, '{}')`,
			c.ChannelID, c.Title, boolInt(c.Tracked), c.Status, c.Source, c.Category, c.Subscribers,
			c.Scores.Overall, c.Opportunity, c.GreekRatio, c.OwnerID, ts(c.CreatedAt), ts(c.UpdatedAt))
		if err != nil {
			return fmt.Errorf("insert creator: %w", err)
		}
		c.ID, _ = res.LastInsertId()
	}
	_, err := s.db.ExecContext(ctx, `UPDATE creators SET channel_id=?, title=?, tracked=?, status=?, source=?, category=?,
		subscribers=?, overall=?, opportunity=?, greek_ratio=?, owner_id=?, updated_at=?, data=? WHERE id=?`,
		c.ChannelID, c.Title, boolInt(c.Tracked), c.Status, c.Source, c.Category, c.Subscribers,
		c.Scores.Overall, c.Opportunity, c.GreekRatio, c.OwnerID, ts(c.UpdatedAt), mustJSON(c), c.ID)
	if err != nil {
		return fmt.Errorf("update creator: %w", err)
	}
	return nil
}

func scanCreator(data string) (*model.Creator, error) {
	var c model.Creator
	if err := json.Unmarshal([]byte(data), &c); err != nil {
		return nil, err
	}
	normalizeCreator(&c)
	return &c, nil
}

// GetCreator loads a creator by id.
func (s *Store) GetCreator(ctx context.Context, id int64) (*model.Creator, error) {
	var data string
	err := s.db.QueryRowContext(ctx, "SELECT data FROM creators WHERE id = ?", id).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	c, err := scanCreator(data)
	if err != nil {
		return nil, err
	}
	c.ID = id
	return c, nil
}

// GetCreatorByChannel loads a creator by YouTube channel id.
func (s *Store) GetCreatorByChannel(ctx context.Context, channelID string) (*model.Creator, error) {
	var id int64
	var data string
	err := s.db.QueryRowContext(ctx, "SELECT id, data FROM creators WHERE channel_id = ?", channelID).Scan(&id, &data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	c, err := scanCreator(data)
	if err != nil {
		return nil, err
	}
	c.ID = id
	return c, nil
}

// ChannelIDs returns the set of known channel ids.
func (s *Store) ChannelIDs(ctx context.Context) (map[string]int64, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT channel_id, id FROM creators")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var ch string
		var id int64
		if err := rows.Scan(&ch, &id); err != nil {
			return nil, err
		}
		out[ch] = id
	}
	return out, rows.Err()
}

// ListCreators returns creators matching the filter.
func (s *Store) ListCreators(ctx context.Context, f CreatorFilter) ([]model.Creator, error) {
	var where []string
	var args []any
	if f.Tracked != nil {
		where = append(where, "tracked = ?")
		args = append(args, boolInt(*f.Tracked))
	}
	if f.Status != "" {
		where = append(where, "status = ?")
		args = append(args, f.Status)
	}
	if f.Source != "" {
		where = append(where, "source = ?")
		args = append(args, f.Source)
	}
	if f.Category != "" {
		where = append(where, "category = ?")
		args = append(args, f.Category)
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		where = append(where, `(title LIKE ? ESCAPE '\' OR channel_id = ? OR data LIKE ? ESCAPE '\')`)
		like := "%" + likeEscape(q) + "%"
		args = append(args, like, q, `%"handle":"`+likeEscape(strings.TrimPrefix(q, "@"))+`%`)
	}
	order := "updated_at DESC"
	switch f.Sort {
	case "overall":
		order = "CASE WHEN overall = 0 THEN 1 ELSE 0 END, overall ASC"
	case "-overall":
		order = "overall DESC"
	case "subs":
		order = "subscribers ASC"
	case "-subs":
		order = "subscribers DESC"
	case "opportunity", "-opportunity":
		order = "opportunity DESC"
	case "title":
		order = "title COLLATE NOCASE ASC"
	case "created":
		order = "created_at DESC"
	}
	q := "SELECT id, data FROM creators"
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += " ORDER BY " + order
	if f.Limit > 0 {
		q += fmt.Sprintf(" LIMIT %d OFFSET %d", f.Limit, f.Offset)
	}
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Creator{}
	for rows.Next() {
		var id int64
		var data string
		if err := rows.Scan(&id, &data); err != nil {
			return nil, err
		}
		c, err := scanCreator(data)
		if err != nil {
			continue
		}
		c.ID = id
		out = append(out, *c)
	}
	return out, rows.Err()
}

// DeleteCreator removes a creator and its videos, snapshots and suggestions.
func (s *Store) DeleteCreator(ctx context.Context, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, q := range []string{
		"DELETE FROM suggestions WHERE creator_id = ?",
		"DELETE FROM briefs WHERE creator_id = ?",
		"DELETE FROM pitch_pages WHERE creator_id = ?",
		"DELETE FROM changes WHERE creator_id = ?",
		"DELETE FROM videos WHERE creator_id = ?",
		"DELETE FROM snapshots WHERE creator_id = ?",
		"DELETE FROM creators WHERE id = ?",
	} {
		if _, err := tx.ExecContext(ctx, q, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// CountCreators counts creators by tracked flag.
func (s *Store) CountCreators(ctx context.Context) (tracked, leads int, err error) {
	err = s.db.QueryRowContext(ctx,
		"SELECT COALESCE(SUM(tracked),0), COALESCE(SUM(1-tracked),0) FROM creators").Scan(&tracked, &leads)
	return
}

// StatusCounts counts creators per pipeline status (all creators).
func (s *Store) StatusCounts(ctx context.Context) (map[string]int, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT status, COUNT(*) FROM creators GROUP BY status")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var st string
		var n int
		if err := rows.Scan(&st, &n); err != nil {
			return nil, err
		}
		out[st] = n
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------------------
// videos
// ---------------------------------------------------------------------------

func normalizeVideo(v *model.Video) {
	if v.Tags == nil {
		v.Tags = []string{}
	}
}

// SaveVideos upserts videos in one transaction.
func (s *Store) SaveVideos(ctx context.Context, videos []model.Video) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.PrepareContext(ctx, `INSERT INTO videos(id, creator_id, published_at, overall, views, is_short, data)
		VALUES (?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET creator_id=excluded.creator_id, published_at=excluded.published_at,
		overall=excluded.overall, views=excluded.views, is_short=excluded.is_short, data=excluded.data`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for i := range videos {
		v := &videos[i]
		normalizeVideo(v)
		overall := 0.0
		if v.Scores != nil {
			overall = v.Scores.Overall
		}
		if _, err := stmt.ExecContext(ctx, v.ID, v.CreatorID, ts(v.PublishedAt), overall, v.Views, boolInt(v.IsShort), mustJSON(v)); err != nil {
			return fmt.Errorf("save video %s: %w", v.ID, err)
		}
	}
	return tx.Commit()
}

// SaveVideo upserts one video.
func (s *Store) SaveVideo(ctx context.Context, v *model.Video) error {
	return s.SaveVideos(ctx, []model.Video{*v})
}

// VideoFilter selects videos of a creator.
type VideoFilter struct {
	CreatorID int64
	Sort      string // newest | oldest | score | -score | views | -views
	Shorts    *bool
	Limit     int
}

// ListVideos returns videos of a creator.
func (s *Store) ListVideos(ctx context.Context, f VideoFilter) ([]model.Video, error) {
	q := "SELECT data FROM videos WHERE creator_id = ?"
	args := []any{f.CreatorID}
	if f.Shorts != nil {
		q += " AND is_short = ?"
		args = append(args, boolInt(*f.Shorts))
	}
	switch f.Sort {
	case "oldest":
		q += " ORDER BY published_at ASC"
	case "score":
		q += " ORDER BY overall ASC"
	case "-score":
		q += " ORDER BY overall DESC"
	case "views":
		q += " ORDER BY views ASC"
	case "-views":
		q += " ORDER BY views DESC"
	default:
		q += " ORDER BY published_at DESC"
	}
	if f.Limit > 0 {
		q += fmt.Sprintf(" LIMIT %d", f.Limit)
	}
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Video{}
	for rows.Next() {
		var data string
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		var v model.Video
		if err := json.Unmarshal([]byte(data), &v); err != nil {
			continue
		}
		normalizeVideo(&v)
		out = append(out, v)
	}
	return out, rows.Err()
}

// GetVideo loads a video.
func (s *Store) GetVideo(ctx context.Context, id string) (*model.Video, error) {
	var data string
	err := s.db.QueryRowContext(ctx, "SELECT data FROM videos WHERE id = ?", id).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var v model.Video
	if err := json.Unmarshal([]byte(data), &v); err != nil {
		return nil, err
	}
	normalizeVideo(&v)
	return &v, nil
}

// DeleteVideosNotIn removes videos of a creator that are not in keep (after a
// re-audit with a smaller window we keep old ones; this is used only on demand).
func (s *Store) DeleteVideosNotIn(ctx context.Context, creatorID int64, keep []string) error {
	if len(keep) == 0 {
		return nil
	}
	ph := strings.TrimSuffix(strings.Repeat("?,", len(keep)), ",")
	args := []any{creatorID}
	for _, k := range keep {
		args = append(args, k)
	}
	_, err := s.db.ExecContext(ctx, "DELETE FROM videos WHERE creator_id = ? AND id NOT IN ("+ph+")", args...)
	return err
}

// VideoHit is a search result row.
type VideoHit struct {
	ID           string  `json:"id"`
	CreatorID    int64   `json:"creatorId"`
	Title        string  `json:"title"`
	ThumbnailURL string  `json:"thumbnailUrl"`
	Overall      float64 `json:"overall"`
	Creator      string  `json:"creator"`
}

// SearchVideos finds videos by title.
func (s *Store) SearchVideos(ctx context.Context, q string, limit int) ([]VideoHit, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT v.id, v.creator_id, json_extract(v.data,'$.title'), json_extract(v.data,'$.thumbnailUrl'), v.overall, c.title
		FROM videos v JOIN creators c ON c.id = v.creator_id
		WHERE json_extract(v.data,'$.title') LIKE ? ESCAPE '\' OR v.id = ?
		ORDER BY v.published_at DESC LIMIT ?`, "%"+likeEscape(q)+"%", q, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []VideoHit{}
	for rows.Next() {
		var h VideoHit
		var thumb sql.NullString
		if err := rows.Scan(&h.ID, &h.CreatorID, &h.Title, &thumb, &h.Overall, &h.Creator); err != nil {
			return nil, err
		}
		h.ThumbnailURL = thumb.String
		out = append(out, h)
	}
	return out, rows.Err()
}

// VideoStats is portfolio-wide video statistics.
type VideoStats struct {
	Videos int     `json:"videos"`
	Avg    float64 `json:"avg"`
}

// CountVideos counts analyzed videos of tracked creators.
func (s *Store) CountVideos(ctx context.Context, trackedOnly bool) (VideoStats, error) {
	q := "SELECT COUNT(*), COALESCE(AVG(NULLIF(v.overall,0)),0) FROM videos v"
	if trackedOnly {
		q += " JOIN creators c ON c.id = v.creator_id WHERE c.tracked = 1"
	}
	var st VideoStats
	err := s.db.QueryRowContext(ctx, q).Scan(&st.Videos, &st.Avg)
	return st, err
}

// ---------------------------------------------------------------------------
// snapshots
// ---------------------------------------------------------------------------

// AddSnapshot records a history point. At most one snapshot per creator per
// hour is kept (the latest wins).
func (s *Store) AddSnapshot(ctx context.Context, sn model.Snapshot) error {
	if sn.At.IsZero() {
		sn.At = time.Now().UTC()
	}
	hourAgo := ts(sn.At.Add(-time.Hour))
	if _, err := s.db.ExecContext(ctx, "DELETE FROM snapshots WHERE creator_id = ? AND at > ?", sn.CreatorID, hourAgo); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, "INSERT INTO snapshots(creator_id, at, data) VALUES (?,?,?)",
		sn.CreatorID, ts(sn.At), mustJSON(sn))
	return err
}

// Snapshots returns the history of a creator (oldest first).
func (s *Store) Snapshots(ctx context.Context, creatorID int64, since time.Time) ([]model.Snapshot, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT data FROM snapshots WHERE creator_id = ? AND at >= ? ORDER BY at ASC",
		creatorID, ts(since))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Snapshot{}
	for rows.Next() {
		var data string
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		var sn model.Snapshot
		if json.Unmarshal([]byte(data), &sn) == nil {
			out = append(out, sn)
		}
	}
	return out, rows.Err()
}

// PortfolioTrend returns the daily average overall score of tracked creators.
func (s *Store) PortfolioTrend(ctx context.Context, since time.Time) ([]TrendPoint, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT substr(s.at,1,10) AS day,
		AVG(json_extract(s.data,'$.overall')), COUNT(DISTINCT s.creator_id)
		FROM snapshots s JOIN creators c ON c.id = s.creator_id
		WHERE c.tracked = 1 AND s.at >= ? AND json_extract(s.data,'$.overall') > 0
		GROUP BY day ORDER BY day`, ts(since))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TrendPoint{}
	for rows.Next() {
		var p TrendPoint
		if err := rows.Scan(&p.Day, &p.Value, &p.Count); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// TrendPoint is a day value.
type TrendPoint struct {
	Day   string  `json:"day"`
	Value float64 `json:"value"`
	Count int     `json:"count"`
}
