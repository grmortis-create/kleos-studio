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

// ---------------------------------------------------------------------------
// YouTube creator invites (internal/api/invites.go). The PKCE verifier is
// stored sealed; it never leaves the studio.
// ---------------------------------------------------------------------------

const inviteSchema = `
CREATE TABLE IF NOT EXISTS yt_invites (
  id         TEXT PRIMARY KEY,
  created_at TEXT NOT NULL,
  expires_at TEXT NOT NULL,
  data       TEXT NOT NULL,
  verifier   TEXT NOT NULL DEFAULT ''
);
`

func (s *Store) migrateInvites(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, inviteSchema); err != nil {
		return fmt.Errorf("migrate invites: %w", err)
	}
	return nil
}

// SaveYouTubeInvite creates an invite, or updates its data (the verifier of
// an existing invite stays when verifier is "").
func (s *Store) SaveYouTubeInvite(ctx context.Context, inv *model.YouTubeInvite, verifier string) error {
	if inv.ID == "" {
		return errors.New("invite without id")
	}
	sealed := ""
	if verifier != "" {
		sealed = s.Seal(verifier)
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO yt_invites (id, created_at, expires_at, data, verifier) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET expires_at = excluded.expires_at, data = excluded.data,
		verifier = CASE WHEN excluded.verifier = '' THEN yt_invites.verifier ELSE excluded.verifier END`,
		inv.ID, ts(inv.CreatedAt), ts(inv.ExpiresAt), mustJSON(inv), sealed)
	return err
}

// GetYouTubeInvite returns an invite and its PKCE verifier.
func (s *Store) GetYouTubeInvite(ctx context.Context, id string) (*model.YouTubeInvite, string, error) {
	var data, sealed string
	err := s.db.QueryRowContext(ctx, "SELECT data, verifier FROM yt_invites WHERE id = ?", id).Scan(&data, &sealed)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", ErrNotFound
	}
	if err != nil {
		return nil, "", err
	}
	var inv model.YouTubeInvite
	if err := json.Unmarshal([]byte(data), &inv); err != nil {
		return nil, "", err
	}
	return &inv, s.Unseal(sealed), nil
}

// ListYouTubeInvites returns the newest invites first. Invites that expired
// more than 30 days ago are deleted.
func (s *Store) ListYouTubeInvites(ctx context.Context, limit int) ([]model.YouTubeInvite, error) {
	_, _ = s.db.ExecContext(ctx, "DELETE FROM yt_invites WHERE expires_at < ?", ts(time.Now().AddDate(0, 0, -30)))
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx, "SELECT data FROM yt_invites ORDER BY created_at DESC LIMIT ?", limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.YouTubeInvite{}
	for rows.Next() {
		var data string
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		var inv model.YouTubeInvite
		if json.Unmarshal([]byte(data), &inv) == nil {
			out = append(out, inv)
		}
	}
	return out, rows.Err()
}

// DeleteYouTubeInvite removes an invite (its link stops working).
func (s *Store) DeleteYouTubeInvite(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM yt_invites WHERE id = ?", id)
	return err
}
