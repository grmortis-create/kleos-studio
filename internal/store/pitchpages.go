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

// Channel analysis pages: a page with charts for a creator, made from public
// data, to send with a pitch. A page holds public YouTube data, so it goes after
// 30 days. Each creator keeps its newest pages only.

const pitchPageSchema = `
CREATE TABLE IF NOT EXISTS pitch_pages (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  creator_id INTEGER NOT NULL,
  created_at TEXT NOT NULL,
  data       TEXT NOT NULL,
  html       BLOB NOT NULL
);
CREATE INDEX IF NOT EXISTS pitch_pages_creator ON pitch_pages(creator_id);
`

const (
	pitchPageKeepDays = 30
	pitchPagesPerLead = 5
)

// storedPitchPage keeps the key of the online copy, sealed. The model never
// sends the key to the browser: only the private link.
type storedPitchPage struct {
	model.PitchPage
	SealedKey string `json:"sealedKey,omitempty"`
}

func (s *Store) migratePitchPages(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, pitchPageSchema); err != nil {
		return fmt.Errorf("migrate pitch pages: %w", err)
	}
	return nil
}

// SavePitchPage stores a new page. It returns the pages that it removed, so
// that their online copies can go too.
func (s *Store) SavePitchPage(ctx context.Context, p *model.PitchPage, html []byte) ([]model.PitchPage, error) {
	if p.CreatedAt.IsZero() {
		p.CreatedAt = time.Now().UTC()
	}
	saved := storedPitchPage{PitchPage: *p, SealedKey: s.Seal(p.LinkKey)}
	saved.URL = "" // made again from the key when the page is read
	raw, err := json.Marshal(saved)
	if err != nil {
		return nil, err
	}
	res, err := s.db.ExecContext(ctx, "INSERT INTO pitch_pages (creator_id, created_at, data, html) VALUES (?, ?, ?, ?)", p.CreatorID, ts(p.CreatedAt), string(raw), html)
	if err != nil {
		return nil, err
	}
	if p.ID, err = res.LastInsertId(); err != nil {
		return nil, err
	}
	list, err := s.ListPitchPages(ctx, p.CreatorID)
	if err != nil {
		return nil, err
	}
	var removed []model.PitchPage
	for i, old := range list {
		if i < pitchPagesPerLead {
			continue
		}
		if err := s.DeletePitchPage(ctx, old.ID); err != nil {
			return removed, err
		}
		removed = append(removed, old)
	}
	return removed, nil
}

// ListPitchPages returns the pages of a creator, the newest first, without the HTML.
func (s *Store) ListPitchPages(ctx context.Context, creatorID int64) ([]model.PitchPage, error) {
	_, _ = s.db.ExecContext(ctx, "DELETE FROM pitch_pages WHERE created_at < ?", ts(time.Now().AddDate(0, 0, -pitchPageKeepDays)))
	rows, err := s.db.QueryContext(ctx, "SELECT id, data FROM pitch_pages WHERE creator_id = ? ORDER BY created_at DESC, id DESC", creatorID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.PitchPage{}
	for rows.Next() {
		var id int64
		var data string
		if err := rows.Scan(&id, &data); err != nil {
			return nil, err
		}
		var sp storedPitchPage
		if err := json.Unmarshal([]byte(data), &sp); err != nil {
			continue
		}
		p := sp.PitchPage
		p.ID, p.LinkKey = id, s.Unseal(sp.SealedKey)
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetPitchPage returns one page with its HTML.
func (s *Store) GetPitchPage(ctx context.Context, id int64) (*model.PitchPage, []byte, error) {
	var data string
	var html []byte
	err := s.db.QueryRowContext(ctx, "SELECT data, html FROM pitch_pages WHERE id = ?", id).Scan(&data, &html)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, ErrNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	var sp storedPitchPage
	if err := json.Unmarshal([]byte(data), &sp); err != nil {
		return nil, nil, err
	}
	p := sp.PitchPage
	p.ID, p.LinkKey = id, s.Unseal(sp.SealedKey)
	return &p, html, nil
}

// DeletePitchPage removes a page.
func (s *Store) DeletePitchPage(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM pitch_pages WHERE id = ?", id)
	return err
}
