package command

import (
	"context"

	"joon/internal/domain"
)

// UpdateTask handles partial updates (toggle done / rename) with optimistic
// concurrency control: the caller supplies the version it last observed.
type UpdateTask struct {
	repo  domain.TaskRepository
	clock domain.Clock
}

// NewUpdateTask constructs an UpdateTask command handler.
func NewUpdateTask(repo domain.TaskRepository, clock domain.Clock) *UpdateTask {
	return &UpdateTask{repo: repo, clock: clock}
}

// UpdateTaskCmd carries optional fields; nil means "leave unchanged".
type UpdateTaskCmd struct {
	UserID  domain.UserID
	ID      domain.TaskID
	Title   *string
	Done    *bool
	Version int64
}

// Handle loads the task, verifies the version precondition, applies the patch
// and persists it with optimistic locking.
func (h *UpdateTask) Handle(ctx context.Context, cmd UpdateTaskCmd) (domain.Task, error) {
	task, err := h.repo.Get(ctx, cmd.UserID, cmd.ID)
	if err != nil {
		return domain.Task{}, err
	}
	if task.Version != cmd.Version {
		return domain.Task{}, domain.ErrVersionConflict
	}

	if cmd.Title != nil {
		title, err := domain.NewTaskTitle(*cmd.Title)
		if err != nil {
			return domain.Task{}, err
		}
		task.Title = title
	}
	if cmd.Done != nil {
		task.Done = *cmd.Done
	}

	task.UpdatedAt = h.clock.Now().UTC()
	if err := h.repo.Update(ctx, &task); err != nil {
		return domain.Task{}, err
	}
	return task, nil
}
