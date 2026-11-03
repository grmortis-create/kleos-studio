package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"kleos/internal/model"
)

// The private links of creators. The key of a link is encrypted at rest.

const linkSchema = `
CREATE TABLE IF NOT EXISTS creator_links (
  creator_id INTEGER PRIMARY KEY,
  data       TEXT NOT NULL
);
`

func (s *Store) migrateLinks(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, linkSchema); err != nil {
		return fmt.Errorf("migrate creator links: %w", err)
	}
	return nil
}

// linkRow is the stored form of a link.
type linkRow struct {
	model.CreatorLink
	SealedKey string `json:"sealedKey"`
}

// SaveCreatorLink stores a link.
func (s *Store) SaveCreatorLink(ctx context.Context, l *model.CreatorLink) error {
	b, err := json.Marshal(linkRow{CreatorLink: *l, SealedKey: s.Seal(l.Key)})
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO creator_links (creator_id, data) VALUES (?, ?)
		ON CONFLICT(creator_id) DO UPDATE SET data = excluded.data`, l.CreatorID, string(b))
	return err
}

func (s *Store) decodeLink(data string) (*model.CreatorLink, error) {
	var row linkRow
	if err := json.Unmarshal([]byte(data), &row); err != nil {
		return nil, err
	}
	l := row.CreatorLink
	l.Key = s.Unseal(row.SealedKey)
	return &l, nil
}

// CreatorLink returns the link of a creator, or nil.
func (s *Store) CreatorLink(ctx context.Context, creatorID int64) (*model.CreatorLink, error) {
	var data string
	err := s.db.QueryRowContext(ctx, "SELECT data FROM creator_links WHERE creator_id = ?", creatorID).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return s.decodeLink(data)
}

// ListCreatorLinks returns all links.
func (s *Store) ListCreatorLinks(ctx context.Context) ([]*model.CreatorLink, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT data FROM creator_links")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.CreatorLink
	for rows.Next() {
		var data string
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		l, err := s.decodeLink(data)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// DeleteCreatorLink removes a link.
func (s *Store) DeleteCreatorLink(ctx context.Context, creatorID int64) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM creator_links WHERE creator_id = ?", creatorID)
	return err
}
