package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
)

// EnsureAdmin creates the first administrator. Later startups do not reset the password.
func (s *Store) EnsureAdmin(ctx context.Context, email, password string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || !strings.Contains(email, "@") || len(email) > 200 {
		return errors.New("ADMIN_EMAIL が不正です")
	}
	var n int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	if password == "" {
		return errors.New("利用者がいないため ADMIN_INITIAL_PASSWORD が必要です")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `INSERT INTO users (id, email, password_hash) VALUES ($1, $2, $3)`, newID(), email, string(hash))
	return err
}

// CreateSession checks the password and returns a new session token.
func (s *Store) CreateSession(ctx context.Context, email, password string) (string, User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	var user User
	var hash string
	err := s.pool.QueryRow(ctx, `SELECT id, email, password_hash FROM users WHERE email=$1`, email).Scan(&user.ID, &user.Email, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		_ = bcrypt.CompareHashAndPassword([]byte("$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"), []byte(password))
		return "", User{}, ErrCredentials
	}
	if err != nil {
		return "", User{}, err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return "", User{}, ErrCredentials
	}
	raw, hashed, err := newSessionToken()
	if err != nil {
		return "", User{}, err
	}
	_, err = s.pool.Exec(ctx, `INSERT INTO sessions (id, user_id, expires_at) VALUES ($1, $2, now() + interval '7 days')`, hashed, user.ID)
	if err != nil {
		return "", User{}, err
	}
	return raw, user, nil
}

// DeleteSession removes the session for a raw cookie token.
func (s *Store) DeleteSession(ctx context.Context, rawToken string) error {
	if rawToken == "" {
		return nil
	}
	_, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE id=$1`, hashToken(rawToken))
	return err
}

// UserBySession returns the user for a raw cookie token.
func (s *Store) UserBySession(ctx context.Context, rawToken string) (User, error) {
	if rawToken == "" {
		return User{}, ErrNotFound
	}
	var user User
	err := s.pool.QueryRow(ctx, `
		SELECT u.id, u.email
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.id=$1 AND s.expires_at > now()
	`, hashToken(rawToken)).Scan(&user.ID, &user.Email)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotFound
	}
	return user, err
}

func newSessionToken() (raw, hashed string, err error) {
	buf := make([]byte, 32)
	if _, err = rand.Read(buf); err != nil {
		return "", "", err
	}
	raw = hex.EncodeToString(buf)
	return raw, hashToken(raw), nil
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
