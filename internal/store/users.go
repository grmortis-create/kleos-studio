package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"kleos/internal/model"
)

var userColors = []string{"#3987e5", "#d95926", "#199e70", "#c98500", "#d55181", "#9085e9", "#e66767", "#008300"}

func hashToken(tok string) string {
	sum := sha256.Sum256([]byte(tok))
	return hex.EncodeToString(sum[:])
}

func randomToken(prefix string) string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return prefix + hex.EncodeToString(b)
}

// CountUsers returns the number of users (0 = open local mode).
func (s *Store) CountUsers(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM users").Scan(&n)
	return n, err
}

// CreateUser adds a team member.
func (s *Store) CreateUser(ctx context.Context, name, email, password, role string) (*model.User, error) {
	email = strings.TrimSpace(strings.ToLower(email))
	if name == "" || email == "" || len(password) < 6 {
		return nil, errors.New("name, e-mail and a password of at least 6 characters are required")
	}
	switch role {
	case model.RoleAdmin, model.RoleEditor, model.RoleViewer:
	default:
		role = model.RoleEditor
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	n, _ := s.CountUsers(ctx)
	u := &model.User{Name: name, Email: email, Role: role, Color: userColors[n%len(userColors)], CreatedAt: time.Now().UTC()}
	res, err := s.db.ExecContext(ctx, "INSERT INTO users(name, email, role, color, pass_hash, created_at) VALUES (?,?,?,?,?,?)",
		u.Name, u.Email, u.Role, u.Color, string(hash), ts(u.CreatedAt))
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return nil, fmt.Errorf("a user with e-mail %s already exists", email)
		}
		return nil, err
	}
	u.ID, _ = res.LastInsertId()
	return u, nil
}

func scanUser(row interface{ Scan(...any) error }) (*model.User, string, error) {
	var u model.User
	var created string
	var seen sql.NullString
	var hash string
	if err := row.Scan(&u.ID, &u.Name, &u.Email, &u.Role, &u.Color, &hash, &created, &seen); err != nil {
		return nil, "", err
	}
	u.CreatedAt = parseTS(created)
	if seen.Valid {
		t := parseTS(seen.String)
		u.LastSeenAt = &t
	}
	return &u, hash, nil
}

const userCols = "id, name, email, role, color, pass_hash, created_at, last_seen_at"

// ListUsers returns all users.
func (s *Store) ListUsers(ctx context.Context) ([]model.User, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+userCols+" FROM users ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.User{}
	for rows.Next() {
		u, _, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *u)
	}
	return out, rows.Err()
}

// GetUser loads a user.
func (s *Store) GetUser(ctx context.Context, id int64) (*model.User, error) {
	u, _, err := scanUser(s.db.QueryRowContext(ctx, "SELECT "+userCols+" FROM users WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return u, err
}

// UpdateUser changes name / role / password (empty values are kept).
func (s *Store) UpdateUser(ctx context.Context, id int64, name, role, password string) error {
	if name != "" {
		if _, err := s.db.ExecContext(ctx, "UPDATE users SET name = ? WHERE id = ?", name, id); err != nil {
			return err
		}
	}
	if role != "" {
		if _, err := s.db.ExecContext(ctx, "UPDATE users SET role = ? WHERE id = ?", role, id); err != nil {
			return err
		}
	}
	if password != "" {
		if len(password) < 6 {
			return errors.New("password must have at least 6 characters")
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		if _, err := s.db.ExecContext(ctx, "UPDATE users SET pass_hash = ? WHERE id = ?", string(hash), id); err != nil {
			return err
		}
	}
	return nil
}

// DeleteUser removes a user and their sessions.
func (s *Store) DeleteUser(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM users WHERE id = ?", id)
	return err
}

// Login checks credentials and creates a session. Returns the session token.
func (s *Store) Login(ctx context.Context, email, password string, ttl time.Duration) (string, *model.User, error) {
	u, hash, err := scanUser(s.db.QueryRowContext(ctx, "SELECT "+userCols+" FROM users WHERE email = ?", strings.TrimSpace(strings.ToLower(email))))
	if err != nil {
		return "", nil, errors.New("wrong e-mail or password")
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return "", nil, errors.New("wrong e-mail or password")
	}
	tok := randomToken("kss_")
	now := time.Now().UTC()
	if _, err := s.db.ExecContext(ctx, "INSERT INTO sessions(token_hash, user_id, created_at, expires_at) VALUES (?,?,?,?)",
		hashToken(tok), u.ID, ts(now), ts(now.Add(ttl))); err != nil {
		return "", nil, err
	}
	return tok, u, nil
}

// SessionUser resolves a session token.
func (s *Store) SessionUser(ctx context.Context, token string) (*model.User, error) {
	var uid int64
	var exp string
	err := s.db.QueryRowContext(ctx, "SELECT user_id, expires_at FROM sessions WHERE token_hash = ?", hashToken(token)).Scan(&uid, &exp)
	if err != nil {
		return nil, ErrNotFound
	}
	if time.Now().UTC().After(parseTS(exp)) {
		_, _ = s.db.ExecContext(ctx, "DELETE FROM sessions WHERE token_hash = ?", hashToken(token))
		return nil, ErrNotFound
	}
	_, _ = s.db.ExecContext(ctx, "UPDATE users SET last_seen_at = ? WHERE id = ?", ts(time.Now()), uid)
	return s.GetUser(ctx, uid)
}

// Logout deletes a session.
func (s *Store) Logout(ctx context.Context, token string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE token_hash = ?", hashToken(token))
	return err
}

// CreateAPIToken creates a token for external tools. The plain token is
// returned once and never stored.
func (s *Store) CreateAPIToken(ctx context.Context, name string, userID int64) (string, *model.APIToken, error) {
	if strings.TrimSpace(name) == "" {
		name = "API token"
	}
	tok := randomToken("kls_")
	t := &model.APIToken{Name: name, Prefix: tok[:10], CreatedAt: time.Now().UTC()}
	res, err := s.db.ExecContext(ctx, "INSERT INTO api_tokens(name, prefix, token_hash, user_id, created_at) VALUES (?,?,?,?,?)",
		t.Name, t.Prefix, hashToken(tok), userID, ts(t.CreatedAt))
	if err != nil {
		return "", nil, err
	}
	t.ID, _ = res.LastInsertId()
	return tok, t, nil
}

// ListAPITokens lists tokens (without secrets).
func (s *Store) ListAPITokens(ctx context.Context) ([]model.APIToken, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, name, prefix, created_at, last_used_at FROM api_tokens ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.APIToken{}
	for rows.Next() {
		var t model.APIToken
		var created string
		var used sql.NullString
		if err := rows.Scan(&t.ID, &t.Name, &t.Prefix, &created, &used); err != nil {
			return nil, err
		}
		t.CreatedAt = parseTS(created)
		if used.Valid {
			u := parseTS(used.String)
			t.LastUsedAt = &u
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// DeleteAPIToken revokes a token.
func (s *Store) DeleteAPIToken(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM api_tokens WHERE id = ?", id)
	return err
}

// TokenUser resolves an API token. ok is false when the token is unknown.
// user is nil when the token belongs to no user (open mode tokens).
func (s *Store) TokenUser(ctx context.Context, token string) (user *model.User, ok bool) {
	var id, uid int64
	err := s.db.QueryRowContext(ctx, "SELECT id, user_id FROM api_tokens WHERE token_hash = ?", hashToken(token)).Scan(&id, &uid)
	if err != nil {
		return nil, false
	}
	_, _ = s.db.ExecContext(ctx, "UPDATE api_tokens SET last_used_at = ? WHERE id = ?", ts(time.Now()), id)
	if uid != 0 {
		if u, err := s.GetUser(ctx, uid); err == nil {
			return u, true
		}
	}
	return nil, true
}
