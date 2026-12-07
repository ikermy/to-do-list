package domain

import "time"

// TaskID is the unique identifier of a task.
type TaskID string

// Task is the aggregate root of the To-Do domain.
type Task struct {
	ID        TaskID
	UserID    UserID
	Title     TaskTitle
	Done      bool
	Version   int64
	CreatedAt time.Time
	UpdatedAt time.Time
	// DueAt is the optional deadline; reminders fire once it is reached.
	DueAt *time.Time
	// NotifyTelegram reports whether this task should trigger a Telegram
	// reminder when DueAt is reached (only matters with notifications on).
	NotifyTelegram bool
}
