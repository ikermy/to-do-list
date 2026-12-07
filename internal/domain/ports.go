package domain

import (
	"context"
	"time"
)

// TaskFilter selects which tasks a query returns.
type TaskFilter int

const (
	// FilterAll returns every task.
	FilterAll TaskFilter = iota
	// FilterActive returns only tasks that are not done.
	FilterActive
	// FilterDone returns only completed tasks.
	FilterDone
)

// TaskRepository is the outbound port for task persistence. Implementations
// live in the adapter layer; the core only depends on this interface.
type TaskRepository interface {
	// Create persists a task; task.UserID identifies the owner.
	Create(ctx context.Context, task *Task) error
	// List returns the user's tasks matching the filter.
	List(ctx context.Context, userID UserID, filter TaskFilter) ([]Task, error)
	// Get returns a task only if it belongs to userID (otherwise ErrTaskNotFound).
	Get(ctx context.Context, userID UserID, id TaskID) (Task, error)
	// Update persists task changes using optimistic locking on task.Version.
	// It returns ErrVersionConflict or ErrTaskNotFound on mismatch.
	Update(ctx context.Context, task *Task) error
	// UpdateSchedule persists the deadline and notification flag, clearing any
	// previous reminder delivery so the new schedule can fire again.
	UpdateSchedule(ctx context.Context, task *Task) error
	// Delete removes a task only if it belongs to userID.
	Delete(ctx context.Context, userID UserID, id TaskID) error
}

// DueReminder is a task whose deadline has been reached and whose owner has
// notifications enabled. It is the read model consumed by the reminder worker.
type DueReminder struct {
	TaskID TaskID
	UserID UserID
	Title  TaskTitle
	DueAt  time.Time
	ChatID int64
}

// ReminderRepository exposes the queries needed to deliver deadline reminders.
// Kept separate from TaskRepository so the core can reason about delivery
// independent of task persistence concerns.
type ReminderRepository interface {
	// ListDueReminders returns undelivered reminders due at or before now.
	ListDueReminders(ctx context.Context, now time.Time, limit int) ([]DueReminder, error)
	// MarkReminderSent records successful delivery so it is not repeated.
	MarkReminderSent(ctx context.Context, id TaskID, at time.Time) error
}

// Clock abstracts time for deterministic testing.
type Clock interface {
	Now() time.Time
}

// IDGenerator abstracts identifier generation for deterministic testing.
type IDGenerator interface {
	NewID() TaskID
}
