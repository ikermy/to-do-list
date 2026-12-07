package reminder_test

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"joon/internal/domain"
	"joon/internal/usecase/reminder"
)

type fakeReminderRepo struct {
	due    []domain.DueReminder
	marked []domain.TaskID
}

func (r *fakeReminderRepo) ListDueReminders(_ context.Context, _ time.Time, _ int) ([]domain.DueReminder, error) {
	return r.due, nil
}

func (r *fakeReminderRepo) MarkReminderSent(_ context.Context, id domain.TaskID, _ time.Time) error {
	r.marked = append(r.marked, id)
	return nil
}

type sentMessage struct {
	chatID int64
	text   string
}

type fakeNotifier struct {
	failChat int64
	sent     []sentMessage
}

func (n *fakeNotifier) SendMessage(_ context.Context, chatID int64, text string) error {
	if chatID == n.failChat {
		return io.ErrUnexpectedEOF
	}
	n.sent = append(n.sent, sentMessage{chatID: chatID, text: text})
	return nil
}

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

func dueReminder(t *testing.T, id domain.TaskID, chatID int64, title string) domain.DueReminder {
	t.Helper()
	titleVO, err := domain.NewTaskTitle(title)
	if err != nil {
		t.Fatalf("title: %v", err)
	}
	return domain.DueReminder{
		TaskID: id,
		UserID: "u1",
		Title:  titleVO,
		DueAt:  time.Now().UTC(),
		ChatID: chatID,
	}
}

func TestNotifyDue_SendsAndMarks(t *testing.T) {
	repo := &fakeReminderRepo{due: []domain.DueReminder{
		dueReminder(t, "t1", 100, "Buy milk"),
		dueReminder(t, "t2", 200, "Ship release"),
	}}
	notifier := &fakeNotifier{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	uc := reminder.NewNotifyDue(repo, notifier, fixedClock{t: time.Now()}, logger, "https://example.test")

	sent, err := uc.Handle(context.Background())
	if err != nil {
		t.Fatalf("handle: %v", err)
	}
	if sent != 2 {
		t.Fatalf("sent = %d, want 2", sent)
	}
	if len(repo.marked) != 2 {
		t.Fatalf("marked = %v, want 2 entries", repo.marked)
	}
	if len(notifier.sent) != 2 {
		t.Fatalf("messages = %d, want 2", len(notifier.sent))
	}
	if notifier.sent[0].chatID != 100 || notifier.sent[1].chatID != 200 {
		t.Fatalf("chat ids = %+v", notifier.sent)
	}
	for _, msg := range notifier.sent {
		if msg.text == "" {
			t.Fatal("empty message text")
		}
	}
}

func TestNotifyDue_FailedSendIsNotMarked(t *testing.T) {
	repo := &fakeReminderRepo{due: []domain.DueReminder{
		dueReminder(t, "t1", 100, "Buy milk"),
		dueReminder(t, "t2", 200, "Ship release"),
	}}
	notifier := &fakeNotifier{failChat: 200}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	uc := reminder.NewNotifyDue(repo, notifier, fixedClock{t: time.Now()}, logger, "")

	sent, err := uc.Handle(context.Background())
	if err != nil {
		t.Fatalf("handle: %v", err)
	}
	if sent != 1 {
		t.Fatalf("sent = %d, want 1", sent)
	}
	if len(repo.marked) != 1 || repo.marked[0] != "t1" {
		t.Fatalf("marked = %v, want [t1]", repo.marked)
	}
	if len(notifier.sent) != 1 || notifier.sent[0].chatID != 100 {
		t.Fatalf("messages = %+v", notifier.sent)
	}
}
