package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"joon/internal/domain"
)

// AuthRepo implements domain.UserRepository and domain.SessionRepository.
type AuthRepo struct {
	writer *sql.DB
	reader *sql.DB
}

// NewAuthRepo constructs an AuthRepo from the split pools.
func NewAuthRepo(db *DB) *AuthRepo {
	return &AuthRepo{writer: db.Writer, reader: db.Reader}
}

const userColumns = "id, telegram_id, username, first_name, last_name, photo_url, telegram_chat_id, notifications_enabled, created_at"

// UpsertTelegramUser inserts a user or updates the profile of an existing one.
func (r *AuthRepo) UpsertTelegramUser(ctx context.Context, user *domain.User) (domain.User, error) {
	const q = `INSERT INTO users (id, telegram_id, username, first_name, last_name, photo_url, created_at)
	           VALUES (?, ?, ?, ?, ?, ?, ?)
	           ON CONFLICT (telegram_id) DO UPDATE SET
	             username = excluded.username,
	             first_name = excluded.first_name,
	             last_name = excluded.last_name,
	             photo_url = excluded.photo_url`
	_, err := r.writer.ExecContext(ctx, q,
		string(user.ID),
		user.TelegramID,
		user.Username,
		user.FirstName,
		user.LastName,
		user.PhotoURL,
		formatTime(user.CreatedAt),
	)
	if err != nil {
		return domain.User{}, fmt.Errorf("upsert user: %w", err)
	}
	return r.getByTelegramID(ctx, user.TelegramID)
}

// GetByID returns a user by application id.
func (r *AuthRepo) GetByID(ctx context.Context, id domain.UserID) (domain.User, error) {
	q := "SELECT " + userColumns + " FROM users WHERE id = ?"
	return scanUser(r.reader.QueryRowContext(ctx, q, string(id)))
}

func (r *AuthRepo) getByTelegramID(ctx context.Context, telegramID int64) (domain.User, error) {
	q := "SELECT " + userColumns + " FROM users WHERE telegram_id = ?"
	return scanUser(r.reader.QueryRowContext(ctx, q, telegramID))
}

// Create inserts a session.
func (r *AuthRepo) Create(ctx context.Context, session *domain.Session) error {
	const q = `INSERT INTO sessions (id, user_id, expires_at, created_at) VALUES (?, ?, ?, ?)`
	_, err := r.writer.ExecContext(ctx, q,
		session.ID,
		string(session.UserID),
		formatTime(session.ExpiresAt),
		formatTime(session.CreatedAt),
	)
	if err != nil {
		return fmt.Errorf("insert session: %w", err)
	}
	return nil
}

// Get returns a session by id.
func (r *AuthRepo) Get(ctx context.Context, id string) (domain.Session, error) {
	const q = `SELECT id, user_id, expires_at, created_at FROM sessions WHERE id = ?`
	var (
		sessionID, userID, expiresAt, createdAt string
	)
	err := r.reader.QueryRowContext(ctx, q, id).Scan(&sessionID, &userID, &expiresAt, &createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Session{}, domain.ErrUnauthenticated
	}
	if err != nil {
		return domain.Session{}, fmt.Errorf("get session: %w", err)
	}
	expires, err := time.Parse(time.RFC3339Nano, expiresAt)
	if err != nil {
		return domain.Session{}, fmt.Errorf("parse session expires_at: %w", err)
	}
	created, err := time.Parse(time.RFC3339Nano, createdAt)
	if err != nil {
		return domain.Session{}, fmt.Errorf("parse session created_at: %w", err)
	}
	return domain.Session{
		ID:        sessionID,
		UserID:    domain.UserID(userID),
		ExpiresAt: expires,
		CreatedAt: created,
	}, nil
}

// Delete removes a session (logout).
func (r *AuthRepo) Delete(ctx context.Context, id string) error {
	if _, err := r.writer.ExecContext(ctx, `DELETE FROM sessions WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

// DeleteExpired removes sessions whose expiry is in the past.
func (r *AuthRepo) DeleteExpired(ctx context.Context, now time.Time) error {
	if _, err := r.writer.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at < ?`, formatTime(now)); err != nil {
		return fmt.Errorf("delete expired sessions: %w", err)
	}
	return nil
}

func scanUser(row rowScanner) (domain.User, error) {
	var (
		id, username, firstName, lastName, photoURL, createdAt string
		telegramID, telegramChatID                             int64
		notificationsEnabled                                   int
	)
	if err := row.Scan(&id, &telegramID, &username, &firstName, &lastName, &photoURL, &telegramChatID, &notificationsEnabled, &createdAt); err != nil {
		return domain.User{}, err
	}
	created, err := time.Parse(time.RFC3339Nano, createdAt)
	if err != nil {
		return domain.User{}, fmt.Errorf("parse user created_at: %w", err)
	}
	return domain.User{
		ID:                   domain.UserID(id),
		TelegramID:           telegramID,
		Username:             username,
		FirstName:            firstName,
		LastName:             lastName,
		PhotoURL:             photoURL,
		TelegramChatID:       telegramChatID,
		NotificationsEnabled: notificationsEnabled != 0,
		CreatedAt:            created,
	}, nil
}

// SetTelegramChat binds a chat id and toggles notifications for the user.
func (r *AuthRepo) SetTelegramChat(ctx context.Context, userID domain.UserID, chatID int64, enabled bool) error {
	_, err := r.writer.ExecContext(ctx,
		`UPDATE users SET telegram_chat_id = ?, notifications_enabled = ? WHERE id = ?`,
		chatID, boolToInt(enabled), string(userID))
	if err != nil {
		return fmt.Errorf("set telegram chat: %w", err)
	}
	return nil
}

// SetNotificationsEnabled toggles notifications without touching the chat id.
func (r *AuthRepo) SetNotificationsEnabled(ctx context.Context, userID domain.UserID, enabled bool) error {
	_, err := r.writer.ExecContext(ctx,
		`UPDATE users SET notifications_enabled = ? WHERE id = ?`, boolToInt(enabled), string(userID))
	if err != nil {
		return fmt.Errorf("set notifications enabled: %w", err)
	}
	return nil
}

// CreateConnectToken stores a one-time Telegram connect token.
func (r *AuthRepo) CreateConnectToken(ctx context.Context, token string, userID domain.UserID, expiresAt time.Time) error {
	const q = `INSERT INTO telegram_connect_tokens (token, user_id, expires_at, created_at) VALUES (?, ?, ?, ?)`
	_, err := r.writer.ExecContext(ctx, q, token, string(userID), formatTime(expiresAt), formatTime(time.Now().UTC()))
	if err != nil {
		return fmt.Errorf("create connect token: %w", err)
	}
	return nil
}

// ConsumeConnectToken validates and atomically marks a token as used.
func (r *AuthRepo) ConsumeConnectToken(ctx context.Context, token string, now time.Time) (domain.UserID, error) {
	tx, err := r.writer.BeginTx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("begin connect token tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var (
		userID, expiresAt string
		usedAt            sql.NullString
	)
	err = tx.QueryRowContext(ctx,
		`SELECT user_id, expires_at, used_at FROM telegram_connect_tokens WHERE token = ?`, token).
		Scan(&userID, &expiresAt, &usedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return "", domain.ErrConnectTokenInvalid
	}
	if err != nil {
		return "", fmt.Errorf("select connect token: %w", err)
	}
	if usedAt.Valid {
		return "", domain.ErrConnectTokenInvalid
	}
	expires, err := time.Parse(time.RFC3339Nano, expiresAt)
	if err != nil {
		return "", fmt.Errorf("parse connect token expires_at: %w", err)
	}
	if now.After(expires) {
		return "", domain.ErrConnectTokenInvalid
	}

	res, err := tx.ExecContext(ctx,
		`UPDATE telegram_connect_tokens SET used_at = ? WHERE token = ? AND used_at IS NULL`,
		formatTime(now), token)
	if err != nil {
		return "", fmt.Errorf("mark connect token used: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return "", fmt.Errorf("connect token rows affected: %w", err)
	}
	if affected == 0 {
		return "", domain.ErrConnectTokenInvalid
	}
	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("commit connect token: %w", err)
	}
	return domain.UserID(userID), nil
}

// DeleteExpiredConnectTokens removes expired and already-used tokens.
func (r *AuthRepo) DeleteExpiredConnectTokens(ctx context.Context, now time.Time) error {
	_, err := r.writer.ExecContext(ctx,
		`DELETE FROM telegram_connect_tokens WHERE expires_at < ? OR used_at IS NOT NULL`, formatTime(now))
	if err != nil {
		return fmt.Errorf("delete expired connect tokens: %w", err)
	}
	return nil
}
