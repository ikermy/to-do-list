package command

import (
	"context"
	"time"

	"joon/internal/domain"
)

// UpdateTaskSchedule changes a task's deadline and its Telegram notification
// flag. Clearing or moving the deadline also re-arms the reminder.
type UpdateTaskSchedule struct {
	repo  domain.TaskRepository
	clock domain.Clock
}

// NewUpdateTaskSchedule constructs the schedule update handler.
func NewUpdateTaskSchedule(repo domain.TaskRepository, clock domain.Clock) *UpdateTaskSchedule {
	return &UpdateTaskSchedule{repo: repo, clock: clock}
}

// UpdateTaskScheduleCmd carries the full desired schedule.
type UpdateTaskScheduleCmd struct {
	UserID         domain.UserID
	ID             domain.TaskID
	DueAt          *time.Time
	NotifyTelegram bool
	Version        int64
}

// Handle loads the task, verifies the version precondition and persists the
// schedule with optimistic locking.
func (h *UpdateTaskSchedule) Handle(ctx context.Context, cmd UpdateTaskScheduleCmd) (domain.Task, error) {
	task, err := h.repo.Get(ctx, cmd.UserID, cmd.ID)
	if err != nil {
		return domain.Task{}, err
	}
	if task.Version != cmd.Version {
		return domain.Task{}, domain.ErrVersionConflict
	}

	if cmd.DueAt != nil {
		normalized := cmd.DueAt.UTC()
		task.DueAt = &normalized
	} else {
		task.DueAt = nil
	}
	task.NotifyTelegram = cmd.NotifyTelegram
	task.UpdatedAt = h.clock.Now().UTC()

	if err := h.repo.UpdateSchedule(ctx, &task); err != nil {
		return domain.Task{}, err
	}
	return task, nil
}
