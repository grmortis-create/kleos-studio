package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"kleos/internal/model"
)

// Studio stats: "Stayed to watch" of Shorts. YouTube shows it only in YouTube
// Studio, no API returns it, so it comes from the owner's Studio export.
// The channel total is stored under the channel id.

const studioStatsSchema = `
CREATE TABLE IF NOT EXISTS studio_stats (
  id     TEXT PRIMARY KEY,
  stayed REAL NOT NULL,
  at     TEXT NOT NULL
);
`

func (s *Store) migrateStudioStats(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, studioStatsSchema); err != nil {
		return fmt.Errorf("migrate studio stats: %w", err)
	}
	return nil
}

// SaveStudioStats stores the newest values; other videos keep theirs.
func (s *Store) SaveStudioStats(ctx context.Context, rows []model.StudioStat) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, r := range rows {
		if _, err := tx.ExecContext(ctx, `INSERT INTO studio_stats(id, stayed, at) VALUES (?,?,?)
			ON CONFLICT(id) DO UPDATE SET stayed = excluded.stayed, at = excluded.at`, r.ID, r.Stayed, ts(r.At)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// StudioStats returns the stored values by video (or channel) id.
func (s *Store) StudioStats(ctx context.Context, ids []string) (map[string]model.StudioStat, error) {
	out := map[string]model.StudioStat{}
	for start := 0; start < len(ids); start += 400 {
		chunk := ids[start:min(start+400, len(ids))]
		args := make([]any, len(chunk))
		for i, id := range chunk {
			args[i] = id
		}
		rows, err := s.db.QueryContext(ctx, "SELECT id, stayed, at FROM studio_stats WHERE id IN ("+
			strings.TrimSuffix(strings.Repeat("?,", len(chunk)), ",")+")", args...)
		if err != nil {
			return nil, err
		}
		if err := scanStudioStats(rows, out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func scanStudioStats(rows *sql.Rows, out map[string]model.StudioStat) error {
	defer rows.Close()
	for rows.Next() {
		var r model.StudioStat
		var at string
		if err := rows.Scan(&r.ID, &r.Stayed, &at); err != nil {
			return err
		}
		r.At, _ = time.Parse(time.RFC3339Nano, at)
		out[r.ID] = r
	}
	return rows.Err()
}
