package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"kleos/internal/model"
)

// Retention reviews: the newest AI review of a video. A review holds numbers
// from YouTube Analytics, so it is deleted after 30 days (run it again for
// fresh data).

const retentionSchema = `
CREATE TABLE IF NOT EXISTS retention_reviews (
  video_id TEXT PRIMARY KEY,
  at       TEXT NOT NULL,
  data     TEXT NOT NULL
);
`

const retentionKeepDays = 30

func (s *Store) migrateRetention(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, retentionSchema); err != nil {
		return fmt.Errorf("migrate retention reviews: %w", err)
	}
	return nil
}

// SaveRetentionReview stores the newest review of a video.
func (s *Store) SaveRetentionReview(ctx context.Context, r *model.RetentionReview) error {
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO retention_reviews (video_id, at, data) VALUES (?, ?, ?)
		ON CONFLICT(video_id) DO UPDATE SET at = excluded.at, data = excluded.data`, r.VideoID, ts(r.At), string(b))
	return err
}

// RetentionReview returns the newest review of a video, or nil.
func (s *Store) RetentionReview(ctx context.Context, videoID string) (*model.RetentionReview, error) {
	_, _ = s.db.ExecContext(ctx, "DELETE FROM retention_reviews WHERE at < ?", ts(time.Now().AddDate(0, 0, -retentionKeepDays)))
	var data string
	err := s.db.QueryRowContext(ctx, "SELECT data FROM retention_reviews WHERE video_id = ?", videoID).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var r model.RetentionReview
	if err := json.Unmarshal([]byte(data), &r); err != nil {
		return nil, err
	}
	return &r, nil
}

// RetentionReviews returns the stored reviews by video id.
func (s *Store) RetentionReviews(ctx context.Context) (map[string]*model.RetentionReview, error) {
	_, _ = s.db.ExecContext(ctx, "DELETE FROM retention_reviews WHERE at < ?", ts(time.Now().AddDate(0, 0, -retentionKeepDays)))
	rows, err := s.db.QueryContext(ctx, "SELECT video_id, data FROM retention_reviews")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]*model.RetentionReview{}
	for rows.Next() {
		var id, data string
		if err := rows.Scan(&id, &data); err != nil {
			return nil, err
		}
		var r model.RetentionReview
		if err := json.Unmarshal([]byte(data), &r); err == nil {
			out[id] = &r
		}
	}
	return out, rows.Err()
}
