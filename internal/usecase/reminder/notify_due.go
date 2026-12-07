package reminder

import (
	"context"
	"fmt"
	"log/slog"

	"joon/internal/domain"
)

const defaultBatchSize = 100

// NotifyDue delivers Telegram reminders for tasks whose deadline has been
// reached. It is safe to call repeatedly: delivered reminders are marked in the
// repository and skipped on the next pass.
type NotifyDue struct {
	repo    domain.ReminderRepository
	notify  domain.Notifier
	clock   domain.Clock
	logger  *slog.Logger
	appURL  string
	maxSize int
}

// NewNotifyDue constructs the reminder use case.
func NewNotifyDue(
	repo domain.ReminderRepository,
	notify domain.Notifier,
	clock domain.Clock,
	logger *slog.Logger,
	appURL string,
) *NotifyDue {
	return &NotifyDue{
		repo:    repo,
		notify:  notify,
		clock:   clock,
		logger:  logger,
		appURL:  appURL,
		maxSize: defaultBatchSize,
	}
}

// Handle performs a single delivery pass and returns the number of reminders
// sent. Individual delivery failures are logged and retried on the next pass.
func (h *NotifyDue) Handle(ctx context.Context) (int, error) {
	now := h.clock.Now().UTC()
	due, err := h.repo.ListDueReminders(ctx, now, h.maxSize)
	if err != nil {
		return 0, err
	}

	sent := 0
	for _, item := range due {
		if err := ctx.Err(); err != nil {
			return sent, err
		}
		if err := h.notify.SendMessage(ctx, item.ChatID, h.format(item)); err != nil {
			h.logger.Warn("send task reminder",
				"task_id", item.TaskID, "user_id", item.UserID, "error", err)
			continue
		}
		if err := h.repo.MarkReminderSent(ctx, item.TaskID, now); err != nil {
			h.logger.Warn("mark reminder sent", "task_id", item.TaskID, "error", err)
			continue
		}
		sent++
	}
	return sent, nil
}

func (h *NotifyDue) format(item domain.DueReminder) string {
	text := fmt.Sprintf(
		"Напоминание о задаче\n«%s»\n\nСрок наступил — отметьте задачу выполненной в приложении.",
		item.Title.String(),
	)
	if h.appURL != "" {
		text += "\n" + h.appURL
	}
	return text
}
