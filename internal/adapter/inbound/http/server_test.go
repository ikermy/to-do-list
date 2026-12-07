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
	"strings"
	"testing"

	httpadapter "joon/internal/adapter/inbound/http"
	"joon/internal/adapter/inbound/http/api"
	"joon/internal/adapter/outbound/sqlite"
	"joon/internal/platform/system"
	"joon/internal/usecase/command"
	"joon/internal/usecase/query"
)

func newTestHandler(t *testing.T, maxBody int64) http.Handler {
	t.Helper()

	db, err := sqlite.Open(filepath.Join(t.TempDir(), "http.db"), 4)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := sqlite.Migrate(context.Background(), db.Writer); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	repo := sqlite.NewRepo(db)
	clock := system.Clock{}
	ids := system.UUIDGenerator{}
	server := httpadapter.NewServer(
		query.NewListTasks(repo),
		command.NewCreateTask(repo, clock, ids),
		command.NewUpdateTask(repo, clock),
		command.NewUpdateTaskSchedule(repo, clock),
		command.NewDeleteTask(repo),
	)

	return httpadapter.NewRouter(httpadapter.RouterConfig{
		Server:       server,
		Logger:       slog.New(slog.NewTextHandler(io.Discard, nil)),
		Ready:        func(ctx context.Context) error { return db.Reader.PingContext(ctx) },
		MaxBodyBytes: maxBody,
	})
}

func doJSON(t *testing.T, h http.Handler, method, path string, body any) *httptest.ResponseRecorder {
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
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decodeTask(t *testing.T, rec *httptest.ResponseRecorder) api.Task {
	t.Helper()
	var task api.Task
	if err := json.Unmarshal(rec.Body.Bytes(), &task); err != nil {
		t.Fatalf("decode task: %v (body=%s)", err, rec.Body.String())
	}
	return task
}

func TestAPI_FullLifecycle(t *testing.T) {
	h := newTestHandler(t, 64<<10)

	create := doJSON(t, h, http.MethodPost, "/api/v1/tasks", map[string]string{"title": "  Buy milk  "})
	if create.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body=%s", create.Code, create.Body.String())
	}
	if got := create.Header().Get("Content-Security-Policy"); got == "" {
		t.Fatal("missing CSP header")
	}
	if create.Header().Get("X-Request-Id") == "" {
		t.Fatal("missing request id")
	}

	task := decodeTask(t, create)
	if task.Title != "Buy milk" {
		t.Fatalf("title = %q", task.Title)
	}
	if task.Done || task.Version != 0 {
		t.Fatalf("unexpected new task: %+v", task)
	}

	list := doJSON(t, h, http.MethodGet, "/api/v1/tasks", nil)
	if list.Code != http.StatusOK {
		t.Fatalf("list status = %d", list.Code)
	}
	var tasks []api.Task
	if err := json.Unmarshal(list.Body.Bytes(), &tasks); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(tasks) != 1 {
		t.Fatalf("list len = %d, want 1", len(tasks))
	}

	patchBody := map[string]any{"done": true, "version": 0}
	patch := doJSON(t, h, http.MethodPatch, "/api/v1/tasks/"+task.Id.String(), patchBody)
	if patch.Code != http.StatusOK {
		t.Fatalf("patch status = %d, body=%s", patch.Code, patch.Body.String())
	}
	updated := decodeTask(t, patch)
	if !updated.Done || updated.Version != 1 {
		t.Fatalf("unexpected update: %+v", updated)
	}

	stale := doJSON(t, h, http.MethodPatch, "/api/v1/tasks/"+task.Id.String(), patchBody)
	if stale.Code != http.StatusConflict {
		t.Fatalf("stale patch status = %d, want 409", stale.Code)
	}
	if ct := stale.Header().Get("Content-Type"); !strings.Contains(ct, "application/problem+json") {
		t.Fatalf("conflict content-type = %q", ct)
	}

	missing := doJSON(t, h, http.MethodPatch, "/api/v1/tasks/6f1f9d2a-0000-4000-8000-000000000000", map[string]any{
		"done":    true,
		"version": 0,
	})
	if missing.Code != http.StatusNotFound {
		t.Fatalf("patch missing status = %d, want 404 (body=%s)", missing.Code, missing.Body.String())
	}

	del := doJSON(t, h, http.MethodDelete, "/api/v1/tasks/"+task.Id.String(), nil)
	if del.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d", del.Code)
	}
	again := doJSON(t, h, http.MethodDelete, "/api/v1/tasks/"+task.Id.String(), nil)
	if again.Code != http.StatusNotFound {
		t.Fatalf("second delete status = %d, want 404", again.Code)
	}
}

func TestAPI_Validation(t *testing.T) {
	h := newTestHandler(t, 64<<10)

	cases := []struct {
		name string
		body any
	}{
		{name: "empty title", body: map[string]string{"title": "   "}},
		{name: "missing title", body: map[string]string{}},
	}
	for _, tc := range cases {
		rec := doJSON(t, h, http.MethodPost, "/api/v1/tasks", tc.body)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: status = %d, want 400 (body=%s)", tc.name, rec.Code, rec.Body.String())
		}
		if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/problem+json") {
			t.Fatalf("%s: content-type = %q", tc.name, ct)
		}
	}

	badUUID := doJSON(t, h, http.MethodDelete, "/api/v1/tasks/not-a-uuid", nil)
	if badUUID.Code != http.StatusBadRequest {
		t.Fatalf("bad uuid status = %d, want 400", badUUID.Code)
	}
}

func TestAPI_BodyTooLarge(t *testing.T) {
	h := newTestHandler(t, 64)

	big := strings.Repeat("x", 200)
	rec := doJSON(t, h, http.MethodPost, "/api/v1/tasks", map[string]string{"title": big})
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413 (body=%s)", rec.Code, rec.Body.String())
	}
}

func TestAPI_Probes(t *testing.T) {
	h := newTestHandler(t, 64<<10)

	if rec := doJSON(t, h, http.MethodGet, "/healthz", nil); rec.Code != http.StatusOK {
		t.Fatalf("healthz = %d", rec.Code)
	}
	if rec := doJSON(t, h, http.MethodGet, "/readyz", nil); rec.Code != http.StatusOK {
		t.Fatalf("readyz = %d", rec.Code)
	}
	if rec := doJSON(t, h, http.MethodGet, "/metrics", nil); rec.Code != http.StatusOK {
		t.Fatalf("metrics = %d", rec.Code)
	}
}
