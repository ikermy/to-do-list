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
	Create(ctx context.Context, task *Task) error
	List(ctx context.Context, filter TaskFilter) ([]Task, error)
	Get(ctx context.Context, id TaskID) (Task, error)
	// Update persists task changes using optimistic locking on task.Version.
	// It returns ErrVersionConflict or ErrTaskNotFound on mismatch.
	Update(ctx context.Context, task *Task) error
	Delete(ctx context.Context, id TaskID) error
}

// Clock abstracts time for deterministic testing.
type Clock interface {
	Now() time.Time
}

// IDGenerator abstracts identifier generation for deterministic testing.
type IDGenerator interface {
	NewID() TaskID
}
