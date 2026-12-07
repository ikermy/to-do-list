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

const userColumns = "id, telegram_id, username, first_name, last_name, photo_url, created_at"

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
		telegramID                                             int64
	)
	if err := row.Scan(&id, &telegramID, &username, &firstName, &lastName, &photoURL, &createdAt); err != nil {
		return domain.User{}, err
	}
	created, err := time.Parse(time.RFC3339Nano, createdAt)
	if err != nil {
		return domain.User{}, fmt.Errorf("parse user created_at: %w", err)
	}
	return domain.User{
		ID:         domain.UserID(id),
		TelegramID: telegramID,
		Username:   username,
		FirstName:  firstName,
		LastName:   lastName,
		PhotoURL:   photoURL,
		CreatedAt:  created,
	}, nil
}
