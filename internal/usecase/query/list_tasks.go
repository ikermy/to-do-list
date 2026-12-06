package query

import (
	"context"

	"joon/internal/domain"
)

// ListTasks is a read-only query handler. Queries never mutate state and can be
// served by a read-only database pool.
type ListTasks struct {
	repo domain.TaskRepository
}

// NewListTasks constructs a ListTasks query handler.
func NewListTasks(repo domain.TaskRepository) *ListTasks {
	return &ListTasks{repo: repo}
}

// Handle returns tasks matching the given filter.
func (h *ListTasks) Handle(ctx context.Context, filter domain.TaskFilter) ([]domain.Task, error) {
	return h.repo.List(ctx, filter)
}
