package command_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"joon/internal/domain"
	"joon/internal/usecase/command"
)

type fakeRepo struct {
	tasks     map[domain.TaskID]domain.Task
	createErr error
	getErr    error
	updateErr error
	deleteErr error
	updated   *domain.Task
	deleted   domain.TaskID
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{tasks: make(map[domain.TaskID]domain.Task)}
}

func (r *fakeRepo) Create(_ context.Context, task *domain.Task) error {
	if r.createErr != nil {
		return r.createErr
	}
	r.tasks[task.ID] = *task
	return nil
}

func (r *fakeRepo) List(_ context.Context, _ domain.UserID, _ domain.TaskFilter) ([]domain.Task, error) {
	out := make([]domain.Task, 0, len(r.tasks))
	for _, t := range r.tasks {
		out = append(out, t)
	}
	return out, nil
}

func (r *fakeRepo) Get(_ context.Context, _ domain.UserID, id domain.TaskID) (domain.Task, error) {
	if r.getErr != nil {
		return domain.Task{}, r.getErr
	}
	t, ok := r.tasks[id]
	if !ok {
		return domain.Task{}, domain.ErrTaskNotFound
	}
	return t, nil
}

func (r *fakeRepo) Update(_ context.Context, task *domain.Task) error {
	if r.updateErr != nil {
		return r.updateErr
	}
	task.Version++
	r.tasks[task.ID] = *task
	cp := *task
	r.updated = &cp
	return nil
}

func (r *fakeRepo) UpdateSchedule(_ context.Context, task *domain.Task) error {
	if r.updateErr != nil {
		return r.updateErr
	}
	task.Version++
	r.tasks[task.ID] = *task
	cp := *task
	r.updated = &cp
	return nil
}

func (r *fakeRepo) Delete(_ context.Context, _ domain.UserID, id domain.TaskID) error {
	if r.deleteErr != nil {
		return r.deleteErr
	}
	if _, ok := r.tasks[id]; !ok {
		return domain.ErrTaskNotFound
	}
	delete(r.tasks, id)
	r.deleted = id
	return nil
}

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

type seqIDs struct{ n int }

func (s *seqIDs) NewID() domain.TaskID {
	s.n++
	return domain.TaskID("id-" + string(rune('0'+s.n)))
}

func mustTitle(t *testing.T) domain.TaskTitle {
	t.Helper()
	title, err := domain.NewTaskTitle("Task")
	if err != nil {
		t.Fatalf("NewTaskTitle: %v", err)
	}
	return title
}

func TestCreateTask_Handle(t *testing.T) {
	t.Parallel()

	repo := newFakeRepo()
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	handler := command.NewCreateTask(repo, fixedClock{t: now}, &seqIDs{})

	task, err := handler.Handle(context.Background(), command.CreateTaskCmd{UserID: "u1", Title: "  Buy milk  "})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if got, want := task.Title.String(), "Buy milk"; got != want {
		t.Fatalf("title = %q, want %q", got, want)
	}
	if task.Done {
		t.Fatal("new task must not be done")
	}
	if task.UserID != "u1" {
		t.Fatalf("user = %q, want u1", task.UserID)
	}
	if task.Version != 0 {
		t.Fatalf("version = %d, want 0", task.Version)
	}
	if !task.CreatedAt.Equal(now) || !task.UpdatedAt.Equal(now) {
		t.Fatalf("timestamps not set: %+v", task)
	}
	if _, ok := repo.tasks[task.ID]; !ok {
		t.Fatal("task was not persisted")
	}
	if !task.NotifyTelegram {
		t.Fatal("notifyTelegram should default to true")
	}
}

func TestCreateTask_NotifyTelegramOverride(t *testing.T) {
	t.Parallel()

	repo := newFakeRepo()
	handler := command.NewCreateTask(repo, fixedClock{}, &seqIDs{})
	disabled := false

	task, err := handler.Handle(context.Background(), command.CreateTaskCmd{
		UserID: "u1", Title: "Quiet task", NotifyTelegram: &disabled,
	})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if task.NotifyTelegram {
		t.Fatal("notifyTelegram = true, want false")
	}
}

func TestCreateTask_InvalidTitle(t *testing.T) {
	t.Parallel()

	repo := newFakeRepo()
	handler := command.NewCreateTask(repo, fixedClock{}, &seqIDs{})

	_, err := handler.Handle(context.Background(), command.CreateTaskCmd{UserID: "u1", Title: "   "})
	if !errors.Is(err, domain.ErrTaskTitleEmpty) {
		t.Fatalf("got %v, want ErrTaskTitleEmpty", err)
	}
	if len(repo.tasks) != 0 {
		t.Fatal("invalid task must not be persisted")
	}
}

func TestUpdateTask_Toggle(t *testing.T) {
	t.Parallel()

	repo := newFakeRepo()
	repo.tasks["t1"] = domain.Task{
		ID:        "t1",
		Title:     mustTitle(t),
		Done:      false,
		Version:   3,
		CreatedAt: time.Unix(0, 0).UTC(),
		UpdatedAt: time.Unix(0, 0).UTC(),
	}
	handler := command.NewUpdateTask(repo, fixedClock{t: time.Unix(100, 0).UTC()})

	done := true
	task, err := handler.Handle(context.Background(), command.UpdateTaskCmd{UserID: "u1", ID: "t1", Done: &done, Version: 3})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if !task.Done {
		t.Fatal("task should be done")
	}
	if task.Version != 4 {
		t.Fatalf("version = %d, want 4", task.Version)
	}
}

func TestUpdateTask_VersionConflict(t *testing.T) {
	t.Parallel()

	repo := newFakeRepo()
	repo.tasks["t1"] = domain.Task{ID: "t1", Title: mustTitle(t), Version: 5}
	handler := command.NewUpdateTask(repo, fixedClock{})

	done := true
	_, err := handler.Handle(context.Background(), command.UpdateTaskCmd{UserID: "u1", ID: "t1", Done: &done, Version: 4})
	if !errors.Is(err, domain.ErrVersionConflict) {
		t.Fatalf("got %v, want ErrVersionConflict", err)
	}
	if repo.updated != nil {
		t.Fatal("task must not be updated on conflict")
	}
}

func TestUpdateTask_InvalidRename(t *testing.T) {
	t.Parallel()

	repo := newFakeRepo()
	repo.tasks["t1"] = domain.Task{ID: "t1", Title: mustTitle(t), Version: 0}
	handler := command.NewUpdateTask(repo, fixedClock{})

	bad := "   "
	_, err := handler.Handle(context.Background(), command.UpdateTaskCmd{UserID: "u1", ID: "t1", Title: &bad, Version: 0})
	if !errors.Is(err, domain.ErrTaskTitleEmpty) {
		t.Fatalf("got %v, want ErrTaskTitleEmpty", err)
	}
}

func TestUpdateTaskSchedule_SetAndClear(t *testing.T) {
	t.Parallel()

	repo := newFakeRepo()
	repo.tasks["t1"] = domain.Task{ID: "t1", Title: mustTitle(t), Version: 2}
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	handler := command.NewUpdateTaskSchedule(repo, fixedClock{t: now})

	due := now.Add(time.Hour)
	task, err := handler.Handle(context.Background(), command.UpdateTaskScheduleCmd{
		UserID: "u1", ID: "t1", DueAt: &due, NotifyTelegram: true, Version: 2,
	})
	if err != nil {
		t.Fatalf("Handle set: %v", err)
	}
	if task.DueAt == nil || !task.DueAt.Equal(due) {
		t.Fatalf("dueAt = %v, want %v", task.DueAt, due)
	}
	if !task.NotifyTelegram || task.Version != 3 {
		t.Fatalf("unexpected task: %+v", task)
	}

	cleared, err := handler.Handle(context.Background(), command.UpdateTaskScheduleCmd{
		UserID: "u1", ID: "t1", DueAt: nil, NotifyTelegram: false, Version: 3,
	})
	if err != nil {
		t.Fatalf("Handle clear: %v", err)
	}
	if cleared.DueAt != nil {
		t.Fatalf("dueAt = %v, want nil", cleared.DueAt)
	}
	if cleared.NotifyTelegram || cleared.Version != 4 {
		t.Fatalf("unexpected cleared task: %+v", cleared)
	}
}

func TestUpdateTaskSchedule_VersionConflict(t *testing.T) {
	t.Parallel()

	repo := newFakeRepo()
	repo.tasks["t1"] = domain.Task{ID: "t1", Title: mustTitle(t), Version: 5}
	handler := command.NewUpdateTaskSchedule(repo, fixedClock{})

	due := time.Now().UTC()
	_, err := handler.Handle(context.Background(), command.UpdateTaskScheduleCmd{
		UserID: "u1", ID: "t1", DueAt: &due, NotifyTelegram: true, Version: 4,
	})
	if !errors.Is(err, domain.ErrVersionConflict) {
		t.Fatalf("got %v, want ErrVersionConflict", err)
	}
	if repo.updated != nil {
		t.Fatal("task must not be updated on conflict")
	}
}

func TestDeleteTask_Handle(t *testing.T) {
	t.Parallel()

	repo := newFakeRepo()
	repo.tasks["t1"] = domain.Task{ID: "t1", Title: mustTitle(t)}
	handler := command.NewDeleteTask(repo)

	if err := handler.Handle(context.Background(), "u1", "t1"); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if repo.deleted != "t1" {
		t.Fatal("task was not deleted")
	}
	if err := handler.Handle(context.Background(), "u1", "missing"); !errors.Is(err, domain.ErrTaskNotFound) {
		t.Fatalf("got %v, want ErrTaskNotFound", err)
	}
}
