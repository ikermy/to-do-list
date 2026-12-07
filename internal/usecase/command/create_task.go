package command

import (
	"context"
	"time"

	"joon/internal/domain"
)

// CreateTask handles creation of a new task.
type CreateTask struct {
	repo  domain.TaskRepository
	clock domain.Clock
	ids   domain.IDGenerator
}

// NewCreateTask constructs a CreateTask command handler.
func NewCreateTask(repo domain.TaskRepository, clock domain.Clock, ids domain.IDGenerator) *CreateTask {
	return &CreateTask{repo: repo, clock: clock, ids: ids}
}

// CreateTaskCmd is the input for creating a task.
type CreateTaskCmd struct {
	UserID domain.UserID
	Title  string
	// DueAt is an optional deadline; nil means the task has no reminder.
	DueAt *time.Time
	// NotifyTelegram defaults to true when nil.
	NotifyTelegram *bool
}

// Handle validates the title, constructs the aggregate and persists it.
func (h *CreateTask) Handle(ctx context.Context, cmd CreateTaskCmd) (domain.Task, error) {
	title, err := domain.NewTaskTitle(cmd.Title)
	if err != nil {
		return domain.Task{}, err
	}

	now := h.clock.Now().UTC()
	var dueAt *time.Time
	if cmd.DueAt != nil {
		normalized := cmd.DueAt.UTC()
		dueAt = &normalized
	}
	notifyTelegram := true
	if cmd.NotifyTelegram != nil {
		notifyTelegram = *cmd.NotifyTelegram
	}
	task := domain.Task{
		ID:             h.ids.NewID(),
		UserID:         cmd.UserID,
		Title:          title,
		Done:           false,
		Version:        0,
		CreatedAt:      now,
		UpdatedAt:      now,
		DueAt:          dueAt,
		NotifyTelegram: notifyTelegram,
	}
	if err := h.repo.Create(ctx, &task); err != nil {
		return domain.Task{}, err
	}
	return task, nil
}
