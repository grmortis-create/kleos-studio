package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"kleos/internal/social"
)

// ---------------------------------------------------------------------------
// Instagram / TikTok accounts and posts of creators (internal/social)
// ---------------------------------------------------------------------------

const socialSchema = `
CREATE TABLE IF NOT EXISTS social_accounts (
  creator_id INTEGER NOT NULL REFERENCES creators(id) ON DELETE CASCADE,
  platform   TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  data       TEXT NOT NULL,
  token      TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (creator_id, platform)
);
CREATE TABLE IF NOT EXISTS social_posts (
  creator_id INTEGER NOT NULL REFERENCES creators(id) ON DELETE CASCADE,
  platform   TEXT NOT NULL,
  id         TEXT NOT NULL,
  posted_at  TEXT NOT NULL,
  data       TEXT NOT NULL,
  PRIMARY KEY (creator_id, platform, id)
);
CREATE INDEX IF NOT EXISTS social_posts_time ON social_posts(creator_id, platform, posted_at DESC);
`

func (s *Store) migrateSocial(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, socialSchema); err != nil {
		return fmt.Errorf("migrate social: %w", err)
	}
	return nil
}

// SaveSocialAccount inserts or updates an account (the stored token is kept).
func (s *Store) SaveSocialAccount(ctx context.Context, a *social.Account) error {
	if a.CreatorID == 0 || !social.ValidPlatform(a.Platform) {
		return errors.New("social account needs a creator and a platform")
	}
	a.UpdatedAt = time.Now().UTC()
	_, err := s.db.ExecContext(ctx, `INSERT INTO social_accounts(creator_id, platform, updated_at, data) VALUES (?,?,?,?)
		ON CONFLICT(creator_id, platform) DO UPDATE SET updated_at = excluded.updated_at, data = excluded.data`,
		a.CreatorID, a.Platform, ts(a.UpdatedAt), mustJSON(a))
	return err
}

// SocialAccount loads one account.
func (s *Store) SocialAccount(ctx context.Context, creatorID int64, platform string) (*social.Account, error) {
	var data, tok string
	err := s.db.QueryRowContext(ctx, "SELECT data, token FROM social_accounts WHERE creator_id = ? AND platform = ?", creatorID, platform).Scan(&data, &tok)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var a social.Account
	if err := json.Unmarshal([]byte(data), &a); err != nil {
		return nil, err
	}
	a.CreatorID, a.Platform, a.Connected = creatorID, platform, tok != ""
	return &a, nil
}

// SocialAccounts returns the accounts of a creator (without tokens).
func (s *Store) SocialAccounts(ctx context.Context, creatorID int64) ([]social.Account, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT platform, data, token != '' FROM social_accounts WHERE creator_id = ? ORDER BY platform", creatorID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []social.Account{}
	for rows.Next() {
		var p, data string
		var connected bool
		if err := rows.Scan(&p, &data, &connected); err != nil {
			return nil, err
		}
		var a social.Account
		if json.Unmarshal([]byte(data), &a) == nil {
			a.CreatorID, a.Platform, a.Connected = creatorID, p, connected
			out = append(out, a)
		}
	}
	return out, rows.Err()
}

// SocialRef names a connected account.
type SocialRef struct {
	CreatorID int64
	Platform  string
}

// ConnectedSocialAccounts lists the accounts with a stored token.
func (s *Store) ConnectedSocialAccounts(ctx context.Context) ([]SocialRef, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT creator_id, platform FROM social_accounts WHERE token != '' ORDER BY creator_id, platform")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SocialRef
	for rows.Next() {
		var r SocialRef
		if err := rows.Scan(&r.CreatorID, &r.Platform); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// SocialToken returns the decrypted token JSON of an account.
func (s *Store) SocialToken(ctx context.Context, creatorID int64, platform string) (string, error) {
	var tok string
	err := s.db.QueryRowContext(ctx, "SELECT token FROM social_accounts WHERE creator_id = ? AND platform = ?", creatorID, platform).Scan(&tok)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && tok == "") {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	return s.Unseal(tok), nil
}

// SetSocialToken stores (encrypted) or clears ("") the token of an account.
func (s *Store) SetSocialToken(ctx context.Context, creatorID int64, platform, tokenJSON string) error {
	_, err := s.db.ExecContext(ctx, "UPDATE social_accounts SET token = ? WHERE creator_id = ? AND platform = ?", s.Seal(tokenJSON), creatorID, platform)
	return err
}

// DeleteSocialAccount removes an account and its posts.
func (s *Store) DeleteSocialAccount(ctx context.Context, creatorID int64, platform string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "DELETE FROM social_posts WHERE creator_id = ? AND platform = ?", creatorID, platform); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM social_accounts WHERE creator_id = ? AND platform = ?", creatorID, platform); err != nil {
		return err
	}
	return tx.Commit()
}

// SaveSocialPosts upserts posts (posts not in the list are kept: an export
// may hold older posts than an API fetch).
func (s *Store) SaveSocialPosts(ctx context.Context, creatorID int64, platform string, posts []social.Post) error {
	if len(posts) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	st, err := tx.PrepareContext(ctx, `INSERT INTO social_posts(creator_id, platform, id, posted_at, data) VALUES (?,?,?,?,?)
		ON CONFLICT(creator_id, platform, id) DO UPDATE SET posted_at = excluded.posted_at, data = excluded.data`)
	if err != nil {
		return err
	}
	defer st.Close()
	for i := range posts {
		p := posts[i]
		if p.ID == "" {
			continue
		}
		p.Platform = platform
		if _, err := st.ExecContext(ctx, creatorID, platform, p.ID, ts(p.PostedAt), mustJSON(p)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// DeleteSocialPosts removes posts by id.
func (s *Store) DeleteSocialPosts(ctx context.Context, creatorID int64, platform string, ids []string) error {
	for _, id := range ids {
		if _, err := s.db.ExecContext(ctx, "DELETE FROM social_posts WHERE creator_id = ? AND platform = ? AND id = ?", creatorID, platform, id); err != nil {
			return err
		}
	}
	return nil
}

// SocialPost loads one post.
func (s *Store) SocialPost(ctx context.Context, creatorID int64, platform, id string) (*social.Post, error) {
	var data string
	err := s.db.QueryRowContext(ctx, "SELECT data FROM social_posts WHERE creator_id = ? AND platform = ? AND id = ?", creatorID, platform, id).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var p social.Post
	if err := json.Unmarshal([]byte(data), &p); err != nil {
		return nil, err
	}
	return &p, nil
}

// SocialPosts returns the posts of an account, newest first (limit <= 0: 200).
func (s *Store) SocialPosts(ctx context.Context, creatorID int64, platform string, limit int) ([]social.Post, error) {
	if limit <= 0 {
		limit = 200
	}
	rows, err := s.db.QueryContext(ctx, "SELECT data FROM social_posts WHERE creator_id = ? AND platform = ? ORDER BY posted_at DESC LIMIT ?", creatorID, platform, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []social.Post{}
	for rows.Next() {
		var data string
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		var p social.Post
		if json.Unmarshal([]byte(data), &p) == nil {
			out = append(out, p)
		}
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------------------
// the agency's Facebook-Login account for Instagram Business Discovery
// ---------------------------------------------------------------------------

const discoveryKey = "social.discovery"

// SaveDiscoveryAccount stores the agency's account (tokens encrypted).
func (s *Store) SaveDiscoveryAccount(d *social.DiscoveryAccount) error {
	c := *d
	c.UserToken, c.PageToken = s.Seal(d.UserToken), s.Seal(d.PageToken)
	return s.PutSetting(discoveryKey, c)
}

// DiscoveryAccount loads the agency's account (ErrNotFound when none).
func (s *Store) DiscoveryAccount() (*social.DiscoveryAccount, error) {
	var d social.DiscoveryAccount
	ok, err := s.GetSetting(discoveryKey, &d)
	if err != nil {
		return nil, err
	}
	if !ok || d.IGUserID == "" {
		return nil, ErrNotFound
	}
	d.UserToken, d.PageToken = s.Unseal(d.UserToken), s.Unseal(d.PageToken)
	return &d, nil
}

// DeleteDiscoveryAccount disconnects the agency's account.
func (s *Store) DeleteDiscoveryAccount() error {
	_, err := s.db.Exec("DELETE FROM settings WHERE key = ?", discoveryKey)
	return err
}
