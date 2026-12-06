package domain

import "time"

// TaskID is the unique identifier of a task.
type TaskID string

// Task is the aggregate root of the To-Do domain.
type Task struct {
	ID        TaskID
	Title     TaskTitle
	Done      bool
	Version   uint64
	CreatedAt time.Time
	UpdatedAt time.Time
}
