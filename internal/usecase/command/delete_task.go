package command

import (
	"context"

	"joon/internal/domain"
)

// DeleteTask handles removal of a task.
type DeleteTask struct {
	repo domain.TaskRepository
}

// NewDeleteTask constructs a DeleteTask command handler.
func NewDeleteTask(repo domain.TaskRepository) *DeleteTask {
	return &DeleteTask{repo: repo}
}

// Handle deletes the task, returning ErrTaskNotFound when absent.
func (h *DeleteTask) Handle(ctx context.Context, userID domain.UserID, id domain.TaskID) error {
	return h.repo.Delete(ctx, userID, id)
}
