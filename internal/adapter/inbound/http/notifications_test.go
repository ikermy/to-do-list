package httpadapter_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	httpadapter "joon/internal/adapter/inbound/http"
	"joon/internal/adapter/outbound/sqlite"
	"joon/internal/domain"
	"joon/internal/platform/system"
	"joon/internal/usecase/command"
	"joon/internal/usecase/query"
)

type fakeNotifier struct {
	mu       sync.Mutex
	messages []string
}

func (f *fakeNotifier) SendMessage(_ context.Context, _ int64, text string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.messages = append(f.messages, text)
	return nil
}

func (f *fakeNotifier) last() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.messages) == 0 {
		return ""
	}
	return f.messages[len(f.messages)-1]
}

func newNotificationsTestHandler(t *testing.T) (http.Handler, string, *fakeNotifier) {
	t.Helper()

	db, err := sqlite.Open(filepath.Join(t.TempDir(), "notify.db"), 4)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := sqlite.Migrate(context.Background(), db.Writer); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	ctx := context.Background()
	repo := sqlite.NewRepo(db)
	authRepo := sqlite.NewAuthRepo(db)
	clock := system.Clock{}
	ids := system.UUIDGenerator{}

	server := httpadapter.NewServer(
		query.NewListTasks(repo),
		command.NewCreateTask(repo, clock, ids),
		command.NewUpdateTask(repo, clock),
		command.NewUpdateTaskSchedule(repo, clock),
		command.NewDeleteTask(repo),
	)

	now := time.Now().UTC()
	alice, err := authRepo.UpsertTelegramUser(ctx, &domain.User{ID: "u-alice", TelegramID: 1001, FirstName: "Alice", CreatedAt: now})
	if err != nil {
		t.Fatalf("upsert alice: %v", err)
	}
	if err := authRepo.Create(ctx, &domain.Session{ID: "sess-alice", UserID: alice.ID, ExpiresAt: now.Add(time.Hour), CreatedAt: now}); err != nil {
		t.Fatalf("create session: %v", err)
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	notifier := &fakeNotifier{}
	authHandler := httpadapter.NewAuthHandler(authRepo, authRepo, "bot-token", "test_bot", time.Hour, true, logger)
	notifications := httpadapter.NewNotificationHandler(authRepo, authRepo, "test_bot")
	webhook := httpadapter.NewTelegramWebhookHandler(authRepo, authRepo, notifier, "test-secret", logger)

	handler := httpadapter.NewRouter(httpadapter.RouterConfig{
		Server:          server,
		Auth:            authHandler,
		Notifications:   notifications,
		TelegramWebhook: webhook,
		Sessions:        authRepo,
		AuthEnabled:     true,
		Logger:          logger,
		MaxBodyBytes:    64 << 10,
	})
	return handler, "sess-alice", notifier
}

func doWebhook(t *testing.T, h http.Handler, secret, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/telegram/webhook", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Telegram-Bot-Api-Secret-Token", secret)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestNotificationsConnectFlow(t *testing.T) {
	h, session, notifier := newNotificationsTestHandler(t)

	if rec := doJSON(t, h, http.MethodPost, "/api/v1/notifications/connect", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("connect without session = %d, want 401", rec.Code)
	}

	rec := doJSONWithSession(t, h, http.MethodPost, "/api/v1/notifications/connect", nil, session)
	if rec.Code != http.StatusOK {
		t.Fatalf("connect = %d, body=%s", rec.Code, rec.Body.String())
	}
	var connect struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &connect); err != nil {
		t.Fatalf("decode connect: %v", err)
	}
	const prefix = "https://t.me/test_bot?start="
	if !strings.HasPrefix(connect.URL, prefix) {
		t.Fatalf("unexpected connect url: %q", connect.URL)
	}
	token := strings.TrimPrefix(connect.URL, prefix)
	if token == "" {
		t.Fatal("empty connect token")
	}

	update := `{"message":{"chat":{"id":555,"type":"private"},"text":"/start ` + token + `"}}`

	if rec := doWebhook(t, h, "wrong-secret", update); rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong secret = %d, want 401", rec.Code)
	}

	if rec := doWebhook(t, h, "test-secret", update); rec.Code != http.StatusOK {
		t.Fatalf("webhook = %d, body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(notifier.last(), "подключены") {
		t.Fatalf("unexpected bot reply: %q", notifier.last())
	}

	me := doJSONWithSession(t, h, http.MethodGet, "/api/v1/auth/me", nil, session)
	var meBody struct {
		NotificationsConnected bool `json:"notificationsConnected"`
	}
	if err := json.Unmarshal(me.Body.Bytes(), &meBody); err != nil {
		t.Fatalf("decode me: %v", err)
	}
	if !meBody.NotificationsConnected {
		t.Fatal("me should report notifications connected")
	}

	if rec := doWebhook(t, h, "test-secret", update); rec.Code != http.StatusOK {
		t.Fatalf("reused token webhook = %d", rec.Code)
	}
	if !strings.Contains(notifier.last(), "недействительна") {
		t.Fatalf("reused token reply = %q", notifier.last())
	}
}
