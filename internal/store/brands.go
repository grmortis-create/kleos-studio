package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"kleos/internal/model"
)

// The brands that work with Greek channels, and the public evidence. Evidence
// holds public YouTube data, so it goes after 30 days unless a scan sees it again.

const brandSchema = `
CREATE TABLE IF NOT EXISTS brands (
  id   INTEGER PRIMARY KEY AUTOINCREMENT,
  key  TEXT NOT NULL UNIQUE,
  data TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS brand_evidence (
  brand_id   INTEGER NOT NULL,
  video_id   TEXT NOT NULL,
  scanned_at TEXT NOT NULL,
  data       TEXT NOT NULL,
  PRIMARY KEY (brand_id, video_id)
);
CREATE TABLE IF NOT EXISTS brand_scans (
  channel_id TEXT PRIMARY KEY,
  at         TEXT NOT NULL
);
`

const brandEvidenceKeepDays = 30

func (s *Store) migrateBrands(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, brandSchema); err != nil {
		return fmt.Errorf("migrate brands: %w", err)
	}
	return nil
}

// UpsertBrand adds a brand, or fills what a known brand misses. It never
// changes the work of the agency: status, notes and contacts stay.
func (s *Store) UpsertBrand(ctx context.Context, b *model.Brand) error {
	var id int64
	var data string
	err := s.db.QueryRowContext(ctx, "SELECT id, data FROM brands WHERE key = ?", b.Key).Scan(&id, &data)
	if errors.Is(err, sql.ErrNoRows) {
		now := time.Now().UTC()
		if b.Status == "" {
			b.Status = model.BrandNew
		}
		b.CreatedAt, b.UpdatedAt = now, now
		raw, err := json.Marshal(b)
		if err != nil {
			return err
		}
		res, err := s.db.ExecContext(ctx, "INSERT INTO brands (key, data) VALUES (?, ?)", b.Key, string(raw))
		if err != nil {
			return err
		}
		b.ID, err = res.LastInsertId()
		return err
	}
	if err != nil {
		return err
	}
	var cur model.Brand
	if err := json.Unmarshal([]byte(data), &cur); err != nil {
		return err
	}
	if cur.Website == "" {
		cur.Website = b.Website
	}
	if cur.Category == "" || cur.Category == "other" {
		cur.Category = b.Category
	}
	cur.Greek = cur.Greek || b.Greek
	if cur.SourceURL == "" {
		cur.SourceURL, cur.Proof, cur.ProofLevel, cur.Year = b.SourceURL, b.Proof, b.ProofLevel, b.Year
	}
	if len(cur.Platforms) == 0 {
		cur.Platforms = b.Platforms
	}
	if cur.Gender == "" {
		cur.Gender = b.Gender
	}
	cur.UpdatedAt = time.Now().UTC()
	raw, err := json.Marshal(cur)
	if err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, "UPDATE brands SET data = ? WHERE id = ?", string(raw), id); err != nil {
		return err
	}
	cur.ID = id
	*b = cur
	return nil
}

// UpdateBrand saves a brand as it is.
func (s *Store) UpdateBrand(ctx context.Context, b *model.Brand) error {
	b.UpdatedAt = time.Now().UTC()
	saved := *b
	saved.Evidence = nil
	raw, err := json.Marshal(saved)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, "UPDATE brands SET data = ?, key = ? WHERE id = ?", string(raw), b.Key, b.ID)
	return err
}

// GetBrand returns one brand with its evidence.
func (s *Store) GetBrand(ctx context.Context, id int64) (*model.Brand, error) {
	list, err := s.ListBrands(ctx)
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].ID == id {
			return &list[i], nil
		}
	}
	return nil, ErrNotFound
}

// DeleteBrand removes a brand and its evidence.
func (s *Store) DeleteBrand(ctx context.Context, id int64) error {
	if _, err := s.db.ExecContext(ctx, "DELETE FROM brand_evidence WHERE brand_id = ?", id); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, "DELETE FROM brands WHERE id = ?", id)
	return err
}

// SaveBrandEvidence stores one piece of evidence.
func (s *Store) SaveBrandEvidence(ctx context.Context, e *model.BrandEvidence) error {
	raw, err := json.Marshal(e)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO brand_evidence (brand_id, video_id, scanned_at, data) VALUES (?, ?, ?, ?)
		ON CONFLICT(brand_id, video_id) DO UPDATE SET scanned_at = excluded.scanned_at, data = excluded.data`, e.BrandID, e.VideoID, ts(e.ScannedAt), string(raw))
	return err
}

// ListBrands returns all brands with their evidence and counts, the brands
// with the most recent work with channels first.
func (s *Store) ListBrands(ctx context.Context) ([]model.Brand, error) {
	_, _ = s.db.ExecContext(ctx, "DELETE FROM brand_evidence WHERE scanned_at < ?", ts(time.Now().AddDate(0, 0, -brandEvidenceKeepDays)))
	rows, err := s.db.QueryContext(ctx, "SELECT id, key, data FROM brands")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Brand{}
	index := map[int64]int{}
	for rows.Next() {
		var id int64
		var key, data string
		if err := rows.Scan(&id, &key, &data); err != nil {
			return nil, err
		}
		var b model.Brand
		if err := json.Unmarshal([]byte(data), &b); err != nil {
			return nil, err
		}
		b.ID, b.Key = id, key
		b.Evidence = []model.BrandEvidence{}
		index[id] = len(out)
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	evRows, err := s.db.QueryContext(ctx, "SELECT brand_id, data FROM brand_evidence")
	if err != nil {
		return nil, err
	}
	defer evRows.Close()
	for evRows.Next() {
		var id int64
		var data string
		if err := evRows.Scan(&id, &data); err != nil {
			return nil, err
		}
		var e model.BrandEvidence
		if err := json.Unmarshal([]byte(data), &e); err != nil {
			continue
		}
		if i, ok := index[id]; ok {
			out[i].Evidence = append(out[i].Evidence, e)
		}
	}
	if err := evRows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		b := &out[i]
		channels := map[string]bool{}
		for _, e := range b.Evidence {
			channels[e.ChannelID+e.Channel] = true
			if e.Kind == "paid" {
				b.Paid++
			}
			b.Views += e.Views
			if e.PublishedAt.After(b.LastSeen) {
				b.LastSeen = e.PublishedAt
			}
			if e.Subscribers > b.TopSubscribers {
				b.TopSubscribers, b.TopChannel = e.Subscribers, e.Channel
			}
		}
		b.Channels, b.Videos = len(channels), len(b.Evidence)
		sort.SliceStable(b.Evidence, func(x, y int) bool { return b.Evidence[x].PublishedAt.After(b.Evidence[y].PublishedAt) })
	}
	proofRank := func(b *model.Brand) int {
		switch b.ProofLevel {
		case model.ProofCampaign:
			return 0
		case model.ProofClient:
			return 1
		case model.ProofWeak:
			return 2
		}
		return 3
	}
	// Proof in videos first. Then the strongest proof on the web, the newest first.
	sort.SliceStable(out, func(i, j int) bool {
		a, b := &out[i], &out[j]
		if a.Channels != b.Channels {
			return a.Channels > b.Channels
		}
		if a.Paid != b.Paid {
			return a.Paid > b.Paid
		}
		if !a.LastSeen.Equal(b.LastSeen) {
			return a.LastSeen.After(b.LastSeen)
		}
		if ra, rb := proofRank(a), proofRank(b); ra != rb {
			return ra < rb
		}
		if a.Greek != b.Greek {
			return a.Greek
		}
		if a.Year != b.Year {
			return a.Year > b.Year
		}
		return a.Name < b.Name
	})
	return out, nil
}

// BrandScanTimes returns when each channel was read.
func (s *Store) BrandScanTimes(ctx context.Context) (map[string]time.Time, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT channel_id, at FROM brand_scans")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]time.Time{}
	for rows.Next() {
		var id, at string
		if err := rows.Scan(&id, &at); err != nil {
			return nil, err
		}
		if t, err := time.Parse(time.RFC3339Nano, at); err == nil {
			out[id] = t
		}
	}
	return out, rows.Err()
}

// MarkBrandScan notes that a channel was read.
func (s *Store) MarkBrandScan(ctx context.Context, channelID string, at time.Time) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO brand_scans (channel_id, at) VALUES (?, ?)
		ON CONFLICT(channel_id) DO UPDATE SET at = excluded.at`, channelID, at.UTC().Format(time.RFC3339Nano))
	return err
}

// ClearBrandScans makes every channel due again.
func (s *Store) ClearBrandScans(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM brand_scans")
	return err
}
