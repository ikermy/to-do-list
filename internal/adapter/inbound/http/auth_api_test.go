package httpadapter_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	httpadapter "joon/internal/adapter/inbound/http"
	"joon/internal/adapter/inbound/http/api"
	"joon/internal/adapter/outbound/sqlite"
	"joon/internal/domain"
	"joon/internal/platform/system"
	"joon/internal/usecase/command"
	"joon/internal/usecase/query"
)

func doJSONWithSession(t *testing.T, h http.Handler, method, path string, body any, sessionID string) *httptest.ResponseRecorder {
	t.Helper()

	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.AddCookie(&http.Cookie{Name: "session", Value: sessionID})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

type meResp struct {
	AuthEnabled   bool `json:"authEnabled"`
	Authenticated bool `json:"authenticated"`
	User          *struct {
		ID string `json:"id"`
	} `json:"user"`
}

func newAuthTestHandler(t *testing.T) (http.Handler, string, string) {
	t.Helper()

	db, err := sqlite.Open(filepath.Join(t.TempDir(), "auth.db"), 4)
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
	bob, err := authRepo.UpsertTelegramUser(ctx, &domain.User{ID: "u-bob", TelegramID: 1002, FirstName: "Bob", CreatedAt: now})
	if err != nil {
		t.Fatalf("upsert bob: %v", err)
	}

	for _, session := range []*domain.Session{
		{ID: "sess-alice", UserID: alice.ID, ExpiresAt: now.Add(time.Hour), CreatedAt: now},
		{ID: "sess-bob", UserID: bob.ID, ExpiresAt: now.Add(time.Hour), CreatedAt: now},
	} {
		if err := authRepo.Create(ctx, session); err != nil {
			t.Fatalf("create session: %v", err)
		}
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	authHandler := httpadapter.NewAuthHandler(authRepo, authRepo, "bot-token", "test_bot", time.Hour, true, logger)

	handler := httpadapter.NewRouter(httpadapter.RouterConfig{
		Server:       server,
		Auth:         authHandler,
		Sessions:     authRepo,
		AuthEnabled:  true,
		Logger:       logger,
		MaxBodyBytes: 64 << 10,
	})
	return handler, "sess-alice", "sess-bob"
}

func TestAPI_RequiresAuthAndIsolatesUsers(t *testing.T) {
	h, aliceSession, bobSession := newAuthTestHandler(t)

	if rec := doJSON(t, h, http.MethodGet, "/api/v1/tasks", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated list = %d, want 401", rec.Code)
	}

	created := doJSONWithSession(t, h, http.MethodPost, "/api/v1/tasks", map[string]string{"title": "Alice task"}, aliceSession)
	if created.Code != http.StatusCreated {
		t.Fatalf("create = %d, body=%s", created.Code, created.Body.String())
	}

	bobList := doJSONWithSession(t, h, http.MethodGet, "/api/v1/tasks", nil, bobSession)
	var bobTasks []api.Task
	if err := json.Unmarshal(bobList.Body.Bytes(), &bobTasks); err != nil {
		t.Fatalf("decode bob tasks: %v", err)
	}
	if len(bobTasks) != 0 {
		t.Fatalf("bob sees %d tasks, want 0", len(bobTasks))
	}

	aliceList := doJSONWithSession(t, h, http.MethodGet, "/api/v1/tasks", nil, aliceSession)
	var aliceTasks []api.Task
	if err := json.Unmarshal(aliceList.Body.Bytes(), &aliceTasks); err != nil {
		t.Fatalf("decode alice tasks: %v", err)
	}
	if len(aliceTasks) != 1 {
		t.Fatalf("alice sees %d tasks, want 1", len(aliceTasks))
	}
}

func TestAPI_Me(t *testing.T) {
	h, aliceSession, _ := newAuthTestHandler(t)

	me := doJSONWithSession(t, h, http.MethodGet, "/api/v1/auth/me", nil, aliceSession)
	var resp meResp
	if err := json.Unmarshal(me.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode me: %v", err)
	}
	if !resp.AuthEnabled || !resp.Authenticated || resp.User == nil || resp.User.ID != "u-alice" {
		t.Fatalf("unexpected me: %+v", resp)
	}

	anon := doJSON(t, h, http.MethodGet, "/api/v1/auth/me", nil)
	var anonResp meResp
	if err := json.Unmarshal(anon.Body.Bytes(), &anonResp); err != nil {
		t.Fatalf("decode anon me: %v", err)
	}
	if !anonResp.AuthEnabled || anonResp.Authenticated {
		t.Fatalf("unexpected anon me: %+v", anonResp)
	}
}
