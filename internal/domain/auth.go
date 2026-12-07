package domain

import (
	"context"
	"errors"
	"time"
)

// UserID identifies an application user.
type UserID string

// GuestUserID is used when Telegram auth is disabled (single-user mode).
const GuestUserID UserID = "guest"

var (
	// ErrUnauthenticated is returned when a request has no valid session while
	// authentication is required.
	ErrUnauthenticated = errors.New("unauthenticated")
	// ErrInvalidAuth is returned when Telegram authentication data fails checks.
	ErrInvalidAuth = errors.New("invalid telegram authentication data")
)

// User is a Telegram-authenticated application user.
type User struct {
	ID         UserID
	TelegramID int64
	Username   string
	FirstName  string
	LastName   string
	PhotoURL   string
	CreatedAt  time.Time
}

// Session is a server-side login session referenced by an opaque cookie value.
type Session struct {
	ID        string
	UserID    UserID
	ExpiresAt time.Time
	CreatedAt time.Time
}

// UserRepository persists users.
type UserRepository interface {
	// UpsertTelegramUser inserts a new user or updates profile fields for an
	// existing telegram_id, returning the stored user.
	UpsertTelegramUser(ctx context.Context, user *User) (User, error)
	GetByID(ctx context.Context, id UserID) (User, error)
}

// SessionRepository persists login sessions.
type SessionRepository interface {
	Create(ctx context.Context, session *Session) error
	Get(ctx context.Context, id string) (Session, error)
	Delete(ctx context.Context, id string) error
	DeleteExpired(ctx context.Context, now time.Time) error
}
