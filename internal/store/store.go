// Package store persists ViewForge data in SQLite (pure Go driver).
//
// Most entities are stored as a JSON document in a `data` column next to a few
// indexed columns used for filtering and sorting. This keeps the schema small
// and lets the shared model evolve without migrations for every new field.
package store

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

// ErrNotFound is returned when a row does not exist.
var ErrNotFound = errors.New("not found")

// Store is the database handle. Safe for concurrent use.
type Store struct {
	db     *sql.DB
	path   string
	aead   cipher.AEAD
	mu     sync.Mutex // serializes writes that read-modify-write
	closed bool
}

// Open opens (and migrates) the database in dataDir/kleos.db.
func Open(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	path := filepath.Join(dataDir, "kleos.db")
	dsn := "file:" + filepath.ToSlash(path) +
		"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(10000)&_pragma=foreign_keys(ON)&_pragma=synchronous(NORMAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}
	db.SetMaxOpenConns(8)
	s := &Store{db: db, path: path}
	if err := s.migrate(context.Background()); err != nil {
		db.Close()
		return nil, err
	}
	if err := s.loadSecretKey(dataDir); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Path is the database file path.
func (s *Store) Path() string { return s.path }

// DB exposes the raw handle (used by tests and backups).
func (s *Store) DB() *sql.DB { return s.db }

// Close closes the database.
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	return s.db.Close()
}

// Size returns the database size in bytes (db + wal).
func (s *Store) Size() int64 {
	var total int64
	for _, p := range []string{s.path, s.path + "-wal"} {
		if st, err := os.Stat(p); err == nil {
			total += st.Size()
		}
	}
	return total
}

// Backup writes a consistent copy of the database to dst.
func (s *Store) Backup(ctx context.Context, dst string) error {
	_ = os.Remove(dst)
	_, err := s.db.ExecContext(ctx, "VACUUM INTO ?", dst)
	return err
}

const schema = `
CREATE TABLE IF NOT EXISTS settings (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS creators (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  channel_id  TEXT NOT NULL UNIQUE,
  title       TEXT NOT NULL DEFAULT '',
  tracked     INTEGER NOT NULL DEFAULT 0,
  status      TEXT NOT NULL DEFAULT 'lead',
  source      TEXT NOT NULL DEFAULT 'manual',
  category    TEXT NOT NULL DEFAULT '',
  subscribers INTEGER NOT NULL DEFAULT 0,
  overall     REAL NOT NULL DEFAULT 0,
  opportunity REAL NOT NULL DEFAULT 0,
  greek_ratio REAL NOT NULL DEFAULT 0,
  owner_id    INTEGER NOT NULL DEFAULT 0,
  created_at  TEXT NOT NULL,
  updated_at  TEXT NOT NULL,
  data        TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS creators_tracked ON creators(tracked, overall);
CREATE INDEX IF NOT EXISTS creators_status ON creators(status);
CREATE TABLE IF NOT EXISTS videos (
  id           TEXT PRIMARY KEY,
  creator_id   INTEGER NOT NULL REFERENCES creators(id) ON DELETE CASCADE,
  published_at TEXT NOT NULL,
  overall      REAL NOT NULL DEFAULT 0,
  views        INTEGER NOT NULL DEFAULT 0,
  is_short     INTEGER NOT NULL DEFAULT 0,
  data         TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS videos_creator ON videos(creator_id, published_at DESC);
CREATE TABLE IF NOT EXISTS snapshots (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  creator_id INTEGER NOT NULL REFERENCES creators(id) ON DELETE CASCADE,
  at         TEXT NOT NULL,
  data       TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS snapshots_creator ON snapshots(creator_id, at);
CREATE TABLE IF NOT EXISTS suggestions (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  creator_id  INTEGER NOT NULL DEFAULT 0,
  video_id    TEXT NOT NULL DEFAULT '',
  task        TEXT NOT NULL,
  provider    TEXT NOT NULL DEFAULT '',
  model       TEXT NOT NULL DEFAULT '',
  status      TEXT NOT NULL DEFAULT 'draft',
  batch_id    TEXT NOT NULL DEFAULT '',
  score_after REAL NOT NULL DEFAULT 0,
  created_at  TEXT NOT NULL,
  data        TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS suggestions_video ON suggestions(video_id, created_at DESC);
CREATE INDEX IF NOT EXISTS suggestions_creator ON suggestions(creator_id, created_at DESC);
CREATE INDEX IF NOT EXISTS suggestions_batch ON suggestions(batch_id);
CREATE TABLE IF NOT EXISTS ai_providers (
  id   TEXT PRIMARY KEY,
  data TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS ai_usage (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  at         TEXT NOT NULL,
  provider   TEXT NOT NULL,
  model      TEXT NOT NULL DEFAULT '',
  task       TEXT NOT NULL DEFAULT '',
  mode       TEXT NOT NULL DEFAULT '',
  in_tokens  INTEGER NOT NULL DEFAULT 0,
  out_tokens INTEGER NOT NULL DEFAULT 0,
  cost       REAL NOT NULL DEFAULT 0,
  latency_ms INTEGER NOT NULL DEFAULT 0,
  ok         INTEGER NOT NULL DEFAULT 1,
  error      TEXT NOT NULL DEFAULT '',
  user       TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS ai_usage_at ON ai_usage(at);
CREATE TABLE IF NOT EXISTS jobs (
  id         TEXT PRIMARY KEY,
  type       TEXT NOT NULL,
  status     TEXT NOT NULL,
  created_at TEXT NOT NULL,
  data       TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS jobs_created ON jobs(created_at DESC);
CREATE TABLE IF NOT EXISTS activity (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  at         TEXT NOT NULL,
  user       TEXT NOT NULL DEFAULT '',
  kind       TEXT NOT NULL,
  message    TEXT NOT NULL,
  creator_id INTEGER NOT NULL DEFAULT 0,
  video_id   TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS activity_at ON activity(at DESC);
CREATE TABLE IF NOT EXISTS users (
  id           INTEGER PRIMARY KEY AUTOINCREMENT,
  name         TEXT NOT NULL,
  email        TEXT NOT NULL UNIQUE COLLATE NOCASE,
  role         TEXT NOT NULL DEFAULT 'editor',
  color        TEXT NOT NULL DEFAULT '',
  pass_hash    TEXT NOT NULL,
  created_at   TEXT NOT NULL,
  last_seen_at TEXT
);
CREATE TABLE IF NOT EXISTS sessions (
  token_hash TEXT PRIMARY KEY,
  user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  created_at TEXT NOT NULL,
  expires_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS api_tokens (
  id           INTEGER PRIMARY KEY AUTOINCREMENT,
  name         TEXT NOT NULL,
  prefix       TEXT NOT NULL,
  token_hash   TEXT NOT NULL UNIQUE,
  user_id      INTEGER NOT NULL DEFAULT 0,
  created_at   TEXT NOT NULL,
  last_used_at TEXT
);
CREATE TABLE IF NOT EXISTS discovery_runs (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  created_at TEXT NOT NULL,
  status     TEXT NOT NULL,
  data       TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS link_health (
  url        TEXT PRIMARY KEY,
  checked_at TEXT NOT NULL,
  data       TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS yt_accounts (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  channel_id TEXT NOT NULL UNIQUE,
  data       TEXT NOT NULL,
  token      TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS changes (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  video_id   TEXT NOT NULL,
  creator_id INTEGER NOT NULL DEFAULT 0,
  at         TEXT NOT NULL,
  data       TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS changes_video ON changes(video_id, at DESC);
CREATE TABLE IF NOT EXISTS briefs (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  creator_id INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL,
  data       TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS briefs_creator ON briefs(creator_id, id DESC);
CREATE TABLE IF NOT EXISTS video_daily (
  video_id TEXT NOT NULL,
  day      TEXT NOT NULL,
  data     TEXT NOT NULL,
  PRIMARY KEY (video_id, day)
);
CREATE INDEX IF NOT EXISTS video_daily_day ON video_daily(day);
CREATE TABLE IF NOT EXISTS clip_jobs (
  id         TEXT PRIMARY KEY,
  video_id   TEXT NOT NULL DEFAULT '',
  creator_id INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL,
  data       TEXT NOT NULL
);
`

func (s *Store) migrate(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, schema); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	if err := s.migrateSocial(ctx); err != nil { // Instagram / TikTok tables (social.go)
		return err
	}
	if err := s.migrateInvites(ctx); err != nil { // YouTube creator invites (invites.go)
		return err
	}
	if err := s.migrateAlerts(ctx); err != nil { // alert decisions and tag ranks (alerts.go)
		return err
	}
	if err := s.migrateRetention(ctx); err != nil { // AI retention reviews (retention.go)
		return err
	}
	if err := s.migrateStudioStats(ctx); err != nil { // "Stayed to watch" from Studio exports (studiostats.go)
		return err
	}
	if err := s.migrateLinks(ctx); err != nil { // private links of creators (links.go)
		return err
	}
	if err := s.migrateSponsors(ctx); err != nil { // sponsor pitches (sponsors.go)
		return err
	}
	if err := s.migrateBrands(ctx); err != nil { // possible sponsors (brands.go)
		return err
	}
	return s.migratePitchPages(ctx) // channel analysis pages (pitchpages.go)
}

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

func ts(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

func parseTS(s string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "null"
	}
	return string(b)
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// likeEscape escapes LIKE wildcards.
func likeEscape(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

// ---------------------------------------------------------------------------
// secrets (AES-GCM with a key file next to the database)
// ---------------------------------------------------------------------------

const secretPrefix = "enc:v1:"

func (s *Store) loadSecretKey(dataDir string) error {
	keyPath := filepath.Join(dataDir, ".secret.key")
	key, err := os.ReadFile(keyPath)
	if errors.Is(err, os.ErrNotExist) {
		key = make([]byte, 32)
		if _, err := rand.Read(key); err != nil {
			return err
		}
		if err := os.WriteFile(keyPath, key, 0o600); err != nil {
			return fmt.Errorf("write secret key: %w", err)
		}
	} else if err != nil {
		return fmt.Errorf("read secret key: %w", err)
	}
	if len(key) != 32 {
		return fmt.Errorf("secret key %s has wrong size", keyPath)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return err
	}
	s.aead, err = cipher.NewGCM(block)
	return err
}

// Seal encrypts a secret for storage ("" stays "").
func (s *Store) Seal(plain string) string {
	if plain == "" || strings.HasPrefix(plain, secretPrefix) {
		return plain
	}
	nonce := make([]byte, s.aead.NonceSize())
	_, _ = rand.Read(nonce)
	out := s.aead.Seal(nonce, nonce, []byte(plain), nil)
	return secretPrefix + base64.StdEncoding.EncodeToString(out)
}

// Unseal decrypts a stored secret. Plain (legacy) values are returned as-is.
func (s *Store) Unseal(stored string) string {
	if !strings.HasPrefix(stored, secretPrefix) {
		return stored
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(stored, secretPrefix))
	if err != nil || len(raw) < s.aead.NonceSize() {
		return ""
	}
	n := s.aead.NonceSize()
	plain, err := s.aead.Open(nil, raw[:n], raw[n:], nil)
	if err != nil {
		return ""
	}
	return string(plain)
}

// ---------------------------------------------------------------------------
// settings
// ---------------------------------------------------------------------------

// GetSetting decodes a JSON setting into v. Returns false if missing.
func (s *Store) GetSetting(key string, v any) (bool, error) {
	var raw string
	err := s.db.QueryRow("SELECT value FROM settings WHERE key = ?", key).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, json.Unmarshal([]byte(raw), v)
}

// PutSetting stores v as JSON.
func (s *Store) PutSetting(key string, v any) error {
	_, err := s.db.Exec(`INSERT INTO settings(key, value) VALUES(?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, mustJSON(v))
	return err
}
