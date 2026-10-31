package store

import (
	"context"
	"fmt"
	"time"

	"kleos/internal/model"
)

// ---------------------------------------------------------------------------
// Alert states (done / dismissed until a day) and daily tag search ranks.
// ---------------------------------------------------------------------------

const alertSchema = `
CREATE TABLE IF NOT EXISTS alert_states (
  id     TEXT PRIMARY KEY,
  status TEXT NOT NULL,
  until  TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS tag_ranks (
  video_id TEXT NOT NULL,
  tag      TEXT NOT NULL,
  day      TEXT NOT NULL,
  rank     INTEGER NOT NULL,
  PRIMARY KEY (video_id, tag, day)
);
`

func (s *Store) migrateAlerts(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, alertSchema); err != nil {
		return fmt.Errorf("migrate alerts: %w", err)
	}
	return nil
}

// AlertState is a decision about an alert.
type AlertState struct {
	Status string    // done | dismissed | open
	Until  time.Time // the decision holds until this time
}

// SetAlertState stores a decision; status "open" removes it.
func (s *Store) SetAlertState(ctx context.Context, id, status string, until time.Time) error {
	if status == "open" {
		_, err := s.db.ExecContext(ctx, "DELETE FROM alert_states WHERE id = ?", id)
		return err
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO alert_states (id, status, until) VALUES (?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET status = excluded.status, until = excluded.until`, id, status, ts(until))
	return err
}

// AlertStates returns the decisions that still hold.
func (s *Store) AlertStates(ctx context.Context) (map[string]AlertState, error) {
	_, _ = s.db.ExecContext(ctx, "DELETE FROM alert_states WHERE until < ?", ts(time.Now()))
	rows, err := s.db.QueryContext(ctx, "SELECT id, status, until FROM alert_states")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]AlertState{}
	for rows.Next() {
		var id, status, until string
		if err := rows.Scan(&id, &status, &until); err != nil {
			return nil, err
		}
		out[id] = AlertState{Status: status, Until: parseTS(until)}
	}
	return out, rows.Err()
}

// SaveTagRanks upserts tag ranks.
func (s *Store) SaveTagRanks(ctx context.Context, ranks []model.TagRank) error {
	for _, r := range ranks {
		if _, err := s.db.ExecContext(ctx, `INSERT INTO tag_ranks (video_id, tag, day, rank) VALUES (?, ?, ?, ?)
			ON CONFLICT(video_id, tag, day) DO UPDATE SET rank = excluded.rank`, r.VideoID, r.Tag, r.Day, r.Rank); err != nil {
			return err
		}
	}
	return nil
}

// TagRanks returns the ranks of a video since a day, oldest first.
func (s *Store) TagRanks(ctx context.Context, videoID, since string) ([]model.TagRank, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT tag, day, rank FROM tag_ranks WHERE video_id = ? AND day >= ? ORDER BY day", videoID, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.TagRank{}
	for rows.Next() {
		r := model.TagRank{VideoID: videoID}
		if err := rows.Scan(&r.Tag, &r.Day, &r.Rank); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
