package store

import (
	"context"
	"encoding/json"
	"fmt"

	"kleos/internal/model"
)

// Sponsor pitches: what the AI wrote for a brand, per creator.

const sponsorSchema = `
CREATE TABLE IF NOT EXISTS sponsor_pitches (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  creator_id INTEGER NOT NULL,
  data       TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS sponsor_pitches_creator ON sponsor_pitches (creator_id, id);
`

func (s *Store) migrateSponsors(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, sponsorSchema); err != nil {
		return fmt.Errorf("migrate sponsor pitches: %w", err)
	}
	return nil
}

// SaveSponsorPitch stores a new pitch and sets its id.
func (s *Store) SaveSponsorPitch(ctx context.Context, p *model.SponsorPitch) error {
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, "INSERT INTO sponsor_pitches (creator_id, data) VALUES (?, ?)", p.CreatorID, string(b))
	if err != nil {
		return err
	}
	p.ID, err = res.LastInsertId()
	return err
}

// ListSponsorPitches returns the pitches of a creator, the newest first.
func (s *Store) ListSponsorPitches(ctx context.Context, creatorID int64) ([]model.SponsorPitch, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, data FROM sponsor_pitches WHERE creator_id = ? ORDER BY id DESC LIMIT 50", creatorID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.SponsorPitch{}
	for rows.Next() {
		var id int64
		var data string
		if err := rows.Scan(&id, &data); err != nil {
			return nil, err
		}
		var p model.SponsorPitch
		if err := json.Unmarshal([]byte(data), &p); err != nil {
			return nil, err
		}
		p.ID = id
		out = append(out, p)
	}
	return out, rows.Err()
}

// DeleteSponsorPitch removes a pitch.
func (s *Store) DeleteSponsorPitch(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM sponsor_pitches WHERE id = ?", id)
	return err
}
