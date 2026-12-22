package auth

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

	"github.com/avpdev/obol/internal/model"
	"golang.org/x/crypto/bcrypt"
)

const (
	sessionTTL        = 30 * 24 * time.Hour
	minPasswordLength = 6
)

type User struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
}

type Status struct {
	Initialized   bool  `json:"initialized"`
	Authenticated bool  `json:"authenticated"`
	User          *User `json:"user,omitempty"`
}

type Service struct {
	db *sql.DB
}

func NewService(db *sql.DB) *Service {
	return &Service{db: db}
}

func (s *Service) IsInitialized(ctx context.Context) (bool, error) {
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM users`).Scan(&count); err != nil {
		return false, fmt.Errorf("count users: %w", err)
	}
	return count > 0, nil
}

// Setup creates the initial owner user when no users exist yet and opens a session.
func (s *Service) Setup(ctx context.Context, username, password string) (*User, string, time.Time, error) {
	username = strings.TrimSpace(username)
	if len(username) < 2 {
		return nil, "", time.Time{}, model.NewValidationError("логин должен содержать минимум 2 символа")
	}
	if len(password) < minPasswordLength {
		return nil, "", time.Time{}, model.NewValidationError("пароль должен содержать минимум 6 символов")
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, "", time.Time{}, fmt.Errorf("hash password: %w", err)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, "", time.Time{}, fmt.Errorf("begin setup tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var count int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(1) FROM users`).Scan(&count); err != nil {
		return nil, "", time.Time{}, fmt.Errorf("check users count: %w", err)
	}
	if count > 0 {
		return nil, "", time.Time{}, model.ErrConflict
	}

	res, err := tx.ExecContext(ctx, `INSERT INTO users (username, password_hash) VALUES (?, ?)`, username, string(hash))
	if err != nil {
		return nil, "", time.Time{}, fmt.Errorf("insert user: %w", err)
	}
	userID, err := res.LastInsertId()
	if err != nil {
		return nil, "", time.Time{}, fmt.Errorf("user last insert id: %w", err)
	}

	token, expiresAt, err := createSessionTx(ctx, tx, userID)
	if err != nil {
		return nil, "", time.Time{}, err
	}

	if err := tx.Commit(); err != nil {
		return nil, "", time.Time{}, fmt.Errorf("commit setup: %w", err)
	}

	return &User{ID: userID, Username: username}, token, expiresAt, nil
}

func (s *Service) Login(ctx context.Context, username, password string) (*User, string, time.Time, error) {
	username = strings.TrimSpace(username)
	if username == "" || password == "" {
		return nil, "", time.Time{}, model.NewValidationError("введите логин и пароль")
	}

	var id int64
	var hash string
	err := s.db.QueryRowContext(ctx, `SELECT id, password_hash FROM users WHERE username = ?`, username).Scan(&id, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", time.Time{}, model.ErrUnauthorized
	}
	if err != nil {
		return nil, "", time.Time{}, fmt.Errorf("query user: %w", err)
	}

	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)); err != nil {
		return nil, "", time.Time{}, model.ErrUnauthorized
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, "", time.Time{}, fmt.Errorf("begin login tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	_, _ = tx.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= strftime('%Y-%m-%dT%H:%M:%SZ', 'now')`)

	token, expiresAt, err := createSessionTx(ctx, tx, id)
	if err != nil {
		return nil, "", time.Time{}, err
	}

	if err := tx.Commit(); err != nil {
		return nil, "", time.Time{}, fmt.Errorf("commit login: %w", err)
	}

	return &User{ID: id, Username: username}, token, expiresAt, nil
}

func (s *Service) ValidateSession(ctx context.Context, rawToken string) (*User, error) {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return nil, model.ErrUnauthorized
	}

	tokenHash := hashToken(rawToken)
	var user User
	var expiresAtStr string
	err := s.db.QueryRowContext(ctx, `
		SELECT u.id, u.username, s.expires_at
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ?
	`, tokenHash).Scan(&user.ID, &user.Username, &expiresAtStr)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, model.ErrUnauthorized
	}
	if err != nil {
		return nil, fmt.Errorf("lookup session: %w", err)
	}

	expiresAt, err := time.Parse(time.RFC3339, expiresAtStr)
	if err != nil || time.Now().UTC().After(expiresAt) {
		_, _ = s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, tokenHash)
		return nil, model.ErrUnauthorized
	}

	return &user, nil
}

func (s *Service) Logout(ctx context.Context, rawToken string) error {
	if strings.TrimSpace(rawToken) == "" {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, hashToken(rawToken))
	return err
}

// RevokeOtherSessions deletes all sessions for userID except the session matching keepRawToken.
func (s *Service) RevokeOtherSessions(ctx context.Context, userID int64, keepRawToken string) error {
	keepRawToken = strings.TrimSpace(keepRawToken)
	if keepRawToken == "" {
		_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, userID)
		return err
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ? AND token_hash != ?`, userID, hashToken(keepRawToken))
	return err
}

func (s *Service) UpdateCredentials(ctx context.Context, userID int64, currentPassword, newUsername, newPassword string) (*User, error) {
	newUsername = strings.TrimSpace(newUsername)
	if len(newUsername) < 2 {
		return nil, model.NewValidationError("логин должен содержать минимум 2 символа")
	}
	if newPassword != "" && len(newPassword) < minPasswordLength {
		return nil, model.NewValidationError("новый пароль должен содержать минимум 6 символов")
	}

	var existingHash string
	err := s.db.QueryRowContext(ctx, `SELECT password_hash FROM users WHERE id = ?`, userID).Scan(&existingHash)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, model.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("fetch user hash: %w", err)
	}

	if err := bcrypt.CompareHashAndPassword([]byte(existingHash), []byte(currentPassword)); err != nil {
		return nil, model.NewValidationError("текущий пароль указан неверно")
	}

	nextHash := existingHash
	if newPassword != "" {
		hashed, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
		if err != nil {
			return nil, fmt.Errorf("hash new password: %w", err)
		}
		nextHash = string(hashed)
	}

	if _, err := s.db.ExecContext(ctx, `
		UPDATE users
		SET username = ?, password_hash = ?, updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		WHERE id = ?
	`, newUsername, nextHash, userID); err != nil {
		return nil, fmt.Errorf("update user credentials: %w", err)
	}

	return &User{ID: userID, Username: newUsername}, nil
}

func createSessionTx(ctx context.Context, tx *sql.Tx, userID int64) (string, time.Time, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", time.Time{}, fmt.Errorf("generate session token: %w", err)
	}
	token := hex.EncodeToString(raw)
	expiresAt := time.Now().UTC().Add(sessionTTL)

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO sessions (user_id, token_hash, expires_at)
		VALUES (?, ?, ?)
	`, userID, hashToken(token), expiresAt.Format(time.RFC3339)); err != nil {
		return "", time.Time{}, fmt.Errorf("insert session: %w", err)
	}
	return token, expiresAt, nil
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
