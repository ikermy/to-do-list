package sqlite_test

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"joon/internal/adapter/outbound/sqlite"
	"joon/internal/domain"
)

func newTestRepo(t *testing.T) *sqlite.Repo {
	t.Helper()

	db, err := sqlite.Open(filepath.Join(t.TempDir(), "test.db"), 4)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close db: %v", err)
		}
	})
	if err := sqlite.Migrate(context.Background(), db.Writer); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return sqlite.NewRepo(db)
}

func newTask(t *testing.T, id, title string) *domain.Task {
	t.Helper()
	titleVO, err := domain.NewTaskTitle(title)
	if err != nil {
		t.Fatalf("title: %v", err)
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	return &domain.Task{ID: domain.TaskID(id), Title: titleVO, CreatedAt: now, UpdatedAt: now}
}

func TestRepo_CRUD(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()

	task := newTask(t, "t1", "  Buy milk  ")
	if err := repo.Create(ctx, task); err != nil {
		t.Fatalf("create: %v", err)
	}

	got, err := repo.Get(ctx, "t1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Title.String() != "Buy milk" {
		t.Fatalf("title = %q", got.Title.String())
	}
	if got.Version != 0 || got.Done {
		t.Fatalf("unexpected fresh task: %+v", got)
	}

	second := newTask(t, "t2", "Ship release")
	second.Done = true
	if err := repo.Create(ctx, second); err != nil {
		t.Fatalf("create second: %v", err)
	}

	all, err := repo.List(ctx, domain.FilterAll)
	if err != nil {
		t.Fatalf("list all: %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("all = %d, want 2", len(all))
	}
	active, _ := repo.List(ctx, domain.FilterActive)
	if len(active) != 1 || active[0].ID != "t1" {
		t.Fatalf("active = %+v", active)
	}
	done, _ := repo.List(ctx, domain.FilterDone)
	if len(done) != 1 || done[0].ID != "t2" {
		t.Fatalf("done = %+v", done)
	}

	got.Done = true
	got.UpdatedAt = got.UpdatedAt.Add(time.Second)
	if err := repo.Update(ctx, &got); err != nil {
		t.Fatalf("update: %v", err)
	}
	if got.Version != 1 {
		t.Fatalf("version after update = %d, want 1", got.Version)
	}
	reloaded, _ := repo.Get(ctx, "t1")
	if !reloaded.Done {
		t.Fatal("task should be done after update")
	}

	if err := repo.Delete(ctx, "t1"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := repo.Get(ctx, "t1"); !errors.Is(err, domain.ErrTaskNotFound) {
		t.Fatalf("get after delete = %v, want ErrTaskNotFound", err)
	}
	if err := repo.Delete(ctx, "t1"); !errors.Is(err, domain.ErrTaskNotFound) {
		t.Fatalf("second delete = %v, want ErrTaskNotFound", err)
	}
}

func TestRepo_OptimisticLock(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()

	task := newTask(t, "t1", "Task")
	if err := repo.Create(ctx, task); err != nil {
		t.Fatalf("create: %v", err)
	}

	first, _ := repo.Get(ctx, "t1")
	second, _ := repo.Get(ctx, "t1")

	if err := repo.Update(ctx, &first); err != nil {
		t.Fatalf("first update: %v", err)
	}
	err := repo.Update(ctx, &second)
	if !errors.Is(err, domain.ErrVersionConflict) {
		t.Fatalf("stale update = %v, want ErrVersionConflict", err)
	}
}

func TestRepo_ConcurrentCreates(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()

	const workers = 32
	var wg sync.WaitGroup
	errs := make(chan error, workers)

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			task := newTask(t, fmt.Sprintf("t-%d", n), fmt.Sprintf("task %d", n))
			if err := repo.Create(ctx, task); err != nil {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		t.Errorf("concurrent create: %v", err)
	}

	all, err := repo.List(ctx, domain.FilterAll)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(all) != workers {
		t.Fatalf("persisted %d tasks, want %d", len(all), workers)
	}
}

func TestRepo_PersistsAcrossReopen(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "persist.db")
	ctx := context.Background()

	first, err := sqlite.Open(path, 2)
	if err != nil {
		t.Fatalf("open first: %v", err)
	}
	if err := sqlite.Migrate(ctx, first.Writer); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	task := newTask(t, "persist-1", "Survives restart")
	task.Done = true
	if err := sqlite.NewRepo(first).Create(ctx, task); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := first.Close(); err != nil {
		t.Fatalf("close first: %v", err)
	}

	second, err := sqlite.Open(path, 2)
	if err != nil {
		t.Fatalf("open second: %v", err)
	}
	t.Cleanup(func() { _ = second.Close() })

	got, err := sqlite.NewRepo(second).Get(ctx, "persist-1")
	if err != nil {
		t.Fatalf("get after reopen: %v", err)
	}
	if got.Title.String() != "Survives restart" || !got.Done {
		t.Fatalf("unexpected task after reopen: %+v", got)
	}
}
