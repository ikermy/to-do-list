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

func newTestDB(t *testing.T) *sqlite.DB {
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
	return db
}

func newTestRepo(t *testing.T) *sqlite.Repo {
	t.Helper()
	return sqlite.NewRepo(newTestDB(t))
}

func newTask(t *testing.T, id, title string) *domain.Task {
	t.Helper()
	titleVO, err := domain.NewTaskTitle(title)
	if err != nil {
		t.Fatalf("title: %v", err)
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	return &domain.Task{
		ID:             domain.TaskID(id),
		UserID:         domain.GuestUserID,
		Title:          titleVO,
		CreatedAt:      now,
		UpdatedAt:      now,
		NotifyTelegram: true,
	}
}

func TestRepo_CRUD(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()

	task := newTask(t, "t1", "  Buy milk  ")
	if err := repo.Create(ctx, task); err != nil {
		t.Fatalf("create: %v", err)
	}

	got, err := repo.Get(ctx, domain.GuestUserID, "t1")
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

	all, err := repo.List(ctx, domain.GuestUserID, domain.FilterAll)
	if err != nil {
		t.Fatalf("list all: %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("all = %d, want 2", len(all))
	}
	active, _ := repo.List(ctx, domain.GuestUserID, domain.FilterActive)
	if len(active) != 1 || active[0].ID != "t1" {
		t.Fatalf("active = %+v", active)
	}
	done, _ := repo.List(ctx, domain.GuestUserID, domain.FilterDone)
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
	reloaded, _ := repo.Get(ctx, domain.GuestUserID, "t1")
	if !reloaded.Done {
		t.Fatal("task should be done after update")
	}

	if err := repo.Delete(ctx, domain.GuestUserID, "t1"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := repo.Get(ctx, domain.GuestUserID, "t1"); !errors.Is(err, domain.ErrTaskNotFound) {
		t.Fatalf("get after delete = %v, want ErrTaskNotFound", err)
	}
	if err := repo.Delete(ctx, domain.GuestUserID, "t1"); !errors.Is(err, domain.ErrTaskNotFound) {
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

	first, _ := repo.Get(ctx, domain.GuestUserID, "t1")
	second, _ := repo.Get(ctx, domain.GuestUserID, "t1")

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

	all, err := repo.List(ctx, domain.GuestUserID, domain.FilterAll)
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

	got, err := sqlite.NewRepo(second).Get(ctx, domain.GuestUserID, "persist-1")
	if err != nil {
		t.Fatalf("get after reopen: %v", err)
	}
	if got.Title.String() != "Survives restart" || !got.Done {
		t.Fatalf("unexpected task after reopen: %+v", got)
	}
}

func TestRepo_IsolatesUsers(t *testing.T) {
	db := newTestDB(t)
	repo := sqlite.NewRepo(db)
	auth := sqlite.NewAuthRepo(db)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Millisecond)

	alice, err := auth.UpsertTelegramUser(ctx, &domain.User{ID: "u-alice", TelegramID: 1001, FirstName: "Alice", CreatedAt: now})
	if err != nil {
		t.Fatalf("upsert alice: %v", err)
	}
	bob, err := auth.UpsertTelegramUser(ctx, &domain.User{ID: "u-bob", TelegramID: 1002, FirstName: "Bob", CreatedAt: now})
	if err != nil {
		t.Fatalf("upsert bob: %v", err)
	}

	task := newTask(t, "t-alice", "Alice task")
	task.UserID = alice.ID
	if err := repo.Create(ctx, task); err != nil {
		t.Fatalf("create: %v", err)
	}

	if _, err := repo.Get(ctx, bob.ID, "t-alice"); !errors.Is(err, domain.ErrTaskNotFound) {
		t.Fatalf("bob get = %v, want ErrTaskNotFound", err)
	}
	list, err := repo.List(ctx, bob.ID, domain.FilterAll)
	if err != nil {
		t.Fatalf("bob list: %v", err)
	}
	if len(list) != 0 {
		t.Fatalf("bob sees %d tasks, want 0", len(list))
	}
	if err := repo.Delete(ctx, bob.ID, "t-alice"); !errors.Is(err, domain.ErrTaskNotFound) {
		t.Fatalf("bob delete = %v, want ErrTaskNotFound", err)
	}

	cross := *task
	cross.UserID = bob.ID
	cross.Done = true
	if err := repo.Update(ctx, &cross); !errors.Is(err, domain.ErrTaskNotFound) {
		t.Fatalf("bob update = %v, want ErrTaskNotFound", err)
	}

	got, err := repo.Get(ctx, alice.ID, "t-alice")
	if err != nil {
		t.Fatalf("alice get: %v", err)
	}
	if got.Done {
		t.Fatal("alice's task must be unchanged")
	}
}

func TestAuthRepo_UpsertAndSession(t *testing.T) {
	db := newTestDB(t)
	auth := sqlite.NewAuthRepo(db)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Millisecond)

	first, err := auth.UpsertTelegramUser(ctx, &domain.User{ID: "u1", TelegramID: 42, FirstName: "Old", CreatedAt: now})
	if err != nil {
		t.Fatalf("first upsert: %v", err)
	}
	second, err := auth.UpsertTelegramUser(ctx, &domain.User{ID: "ignored", TelegramID: 42, FirstName: "New", CreatedAt: now})
	if err != nil {
		t.Fatalf("second upsert: %v", err)
	}
	if second.ID != first.ID {
		t.Fatalf("upsert changed id: %q -> %q", first.ID, second.ID)
	}
	if second.FirstName != "New" {
		t.Fatalf("profile not updated: %q", second.FirstName)
	}

	session := &domain.Session{ID: "sess-1", UserID: first.ID, ExpiresAt: now.Add(time.Hour), CreatedAt: now}
	if err := auth.Create(ctx, session); err != nil {
		t.Fatalf("create session: %v", err)
	}
	got, err := auth.Get(ctx, "sess-1")
	if err != nil {
		t.Fatalf("get session: %v", err)
	}
	if got.UserID != first.ID {
		t.Fatalf("session user = %q", got.UserID)
	}

	if err := auth.Delete(ctx, "sess-1"); err != nil {
		t.Fatalf("delete session: %v", err)
	}
	if _, err := auth.Get(ctx, "sess-1"); !errors.Is(err, domain.ErrUnauthenticated) {
		t.Fatalf("get deleted session = %v, want ErrUnauthenticated", err)
	}
}

func TestAuthRepo_ConnectToken(t *testing.T) {
	db := newTestDB(t)
	auth := sqlite.NewAuthRepo(db)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Millisecond)

	user, err := auth.UpsertTelegramUser(ctx, &domain.User{ID: "u1", TelegramID: 7, FirstName: "Alice", CreatedAt: now})
	if err != nil {
		t.Fatalf("upsert user: %v", err)
	}

	if err := auth.CreateConnectToken(ctx, "tok-1", user.ID, now.Add(10*time.Minute)); err != nil {
		t.Fatalf("create token: %v", err)
	}
	got, err := auth.ConsumeConnectToken(ctx, "tok-1", now)
	if err != nil {
		t.Fatalf("consume token: %v", err)
	}
	if got != user.ID {
		t.Fatalf("token user = %q, want %q", got, user.ID)
	}
	if _, err := auth.ConsumeConnectToken(ctx, "tok-1", now); !errors.Is(err, domain.ErrConnectTokenInvalid) {
		t.Fatalf("reuse = %v, want ErrConnectTokenInvalid", err)
	}

	if err := auth.CreateConnectToken(ctx, "tok-2", user.ID, now.Add(-time.Minute)); err != nil {
		t.Fatalf("create expired token: %v", err)
	}
	if _, err := auth.ConsumeConnectToken(ctx, "tok-2", now); !errors.Is(err, domain.ErrConnectTokenInvalid) {
		t.Fatalf("expired = %v, want ErrConnectTokenInvalid", err)
	}

	if err := auth.SetTelegramChat(ctx, user.ID, 555, true); err != nil {
		t.Fatalf("set telegram chat: %v", err)
	}
	reloaded, err := auth.GetByID(ctx, user.ID)
	if err != nil {
		t.Fatalf("get user: %v", err)
	}
	if reloaded.TelegramChatID != 555 || !reloaded.NotificationsEnabled {
		t.Fatalf("unexpected user after connect: %+v", reloaded)
	}

	if err := auth.SetNotificationsEnabled(ctx, user.ID, false); err != nil {
		t.Fatalf("disable notifications: %v", err)
	}
	reloaded, _ = auth.GetByID(ctx, user.ID)
	if reloaded.NotificationsEnabled {
		t.Fatal("notifications should be disabled")
	}
}
