package sqlite_test

import (
	"context"
	"testing"
	"time"

	"joon/internal/adapter/outbound/sqlite"
	"joon/internal/domain"
)

func TestRepo_DueReminders(t *testing.T) {
	db := newTestDB(t)
	repo := sqlite.NewRepo(db)
	authRepo := sqlite.NewAuthRepo(db)
	ctx := context.Background()

	user, err := authRepo.UpsertTelegramUser(ctx, &domain.User{
		TelegramID: 42,
		Username:   "tester",
		FirstName:  "Test",
	})
	if err != nil {
		t.Fatalf("upsert user: %v", err)
	}
	if err := authRepo.SetTelegramChat(ctx, user.ID, 777, true); err != nil {
		t.Fatalf("set chat: %v", err)
	}

	now := time.Now().UTC().Truncate(time.Millisecond)
	past := now.Add(-time.Minute)
	future := now.Add(time.Hour)

	title := func(v string) domain.TaskTitle {
		vo, err := domain.NewTaskTitle(v)
		if err != nil {
			t.Fatalf("title: %v", err)
		}
		return vo
	}

	overdue := &domain.Task{
		ID: "overdue", UserID: user.ID, Title: title("Overdue task"),
		CreatedAt: now, UpdatedAt: now, DueAt: &past,
	}
	futureTask := &domain.Task{
		ID: "future", UserID: user.ID, Title: title("Future task"),
		CreatedAt: now, UpdatedAt: now, DueAt: &future,
	}
	noDue := &domain.Task{
		ID: "nodue", UserID: user.ID, Title: title("No due"),
		CreatedAt: now, UpdatedAt: now,
	}
	for _, task := range []*domain.Task{overdue, futureTask, noDue} {
		if err := repo.Create(ctx, task); err != nil {
			t.Fatalf("create %s: %v", task.ID, err)
		}
	}

	reminders, err := repo.ListDueReminders(ctx, now, 10)
	if err != nil {
		t.Fatalf("list due: %v", err)
	}
	if len(reminders) != 1 {
		t.Fatalf("reminders = %+v, want 1", reminders)
	}
	got := reminders[0]
	if got.TaskID != "overdue" || got.ChatID != 777 || got.Title.String() != "Overdue task" {
		t.Fatalf("unexpected reminder: %+v", got)
	}

	if err := repo.MarkReminderSent(ctx, "overdue", now); err != nil {
		t.Fatalf("mark sent: %v", err)
	}
	reminders, err = repo.ListDueReminders(ctx, now, 10)
	if err != nil {
		t.Fatalf("list due after mark: %v", err)
	}
	if len(reminders) != 0 {
		t.Fatalf("reminders after mark = %+v, want 0", reminders)
	}

	// A completed task is never reminded even if overdue and unmarked.
	another := &domain.Task{
		ID: "done", UserID: user.ID, Title: title("Done task"),
		CreatedAt: now, UpdatedAt: now, DueAt: &past, Done: true,
	}
	if err := repo.Create(ctx, another); err != nil {
		t.Fatalf("create done: %v", err)
	}
	reminders, err = repo.ListDueReminders(ctx, now, 10)
	if err != nil {
		t.Fatalf("list due final: %v", err)
	}
	if len(reminders) != 0 {
		t.Fatalf("reminders final = %+v, want 0", reminders)
	}
}

func TestRepo_PersistsDueAt(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Millisecond)
	due := now.Add(2 * time.Hour)

	task := newTask(t, "with-due", "Pay bills")
	task.DueAt = &due
	if err := repo.Create(ctx, task); err != nil {
		t.Fatalf("create: %v", err)
	}

	got, err := repo.Get(ctx, domain.GuestUserID, "with-due")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.DueAt == nil || !got.DueAt.Equal(due) {
		t.Fatalf("dueAt = %v, want %v", got.DueAt, due)
	}
}
