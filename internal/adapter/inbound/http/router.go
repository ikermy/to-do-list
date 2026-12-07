package httpadapter

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"joon/internal/adapter/inbound/http/api"
	"joon/internal/domain"
)

// RouterConfig carries the dependencies needed to assemble the HTTP handler.
type RouterConfig struct {
	Server          *Server
	Auth            *AuthHandler
	Notifications   *NotificationHandler
	TelegramWebhook *TelegramWebhookHandler
	Sessions        domain.SessionRepository
	AuthEnabled     bool
	Logger          *slog.Logger
	WebFS           fs.FS
	Ready           func(context.Context) error
	MaxBodyBytes    int64
}

// NewRouter assembles the API, auth, health/readiness probes, metrics, optional
// SPA static hosting and the middleware chain.
func NewRouter(cfg RouterConfig) http.Handler {
	// The API subtree gets session resolution so both generated task handlers and
	// the auth endpoints see the current user.
	apiMux := http.NewServeMux()
	strict := api.NewStrictHandlerWithOptions(cfg.Server, nil, api.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  requestErrorHandler,
		ResponseErrorHandlerFunc: responseErrorHandler(cfg.Logger),
	})
	api.HandlerFromMux(strict, apiMux)

	if cfg.Auth != nil {
		apiMux.HandleFunc("GET /api/v1/auth/telegram", cfg.Auth.TelegramCallback)
		apiMux.HandleFunc("GET /api/v1/auth/me", cfg.Auth.Me)
		apiMux.HandleFunc("POST /api/v1/auth/logout", cfg.Auth.Logout)
	}
	if cfg.Notifications != nil {
		apiMux.HandleFunc("POST /api/v1/notifications/connect", cfg.Notifications.Connect)
		apiMux.HandleFunc("DELETE /api/v1/notifications/connect", cfg.Notifications.Disconnect)
	}
	if cfg.TelegramWebhook != nil {
		apiMux.Handle("POST /api/v1/telegram/webhook", cfg.TelegramWebhook)
	}

	apiHandler := withSession(cfg.Sessions, cfg.AuthEnabled, apiMux)

	mux := http.NewServeMux()
	mux.Handle("/api/", apiHandler)

	metrics := NewMetrics()
	mux.Handle("GET /metrics", metrics.Handler())

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "ok")
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if cfg.Ready != nil {
			if err := cfg.Ready(r.Context()); err != nil {
				http.Error(w, "not ready", http.StatusServiceUnavailable)
				return
			}
		}
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "ready")
	})

	if cfg.WebFS != nil {
		mux.Handle("/", spaHandler(cfg.WebFS))
	} else {
		mux.HandleFunc("/", http.NotFound)
	}

	var h http.Handler = mux
	h = metrics.Middleware(h)
	if cfg.MaxBodyBytes > 0 {
		h = withMaxBytes(cfg.MaxBodyBytes, h)
	}
	h = withSecurityHeaders(h)
	h = withLogging(cfg.Logger, h)
	h = withRecover(cfg.Logger, h)
	h = withRequestID(h)
	h = otelhttp.NewHandler(h, "http.server")
	return h
}

// spaHandler serves static assets and falls back to index.html for client-side
// routing. API paths are never masked by the SPA fallback.
func spaHandler(fsys fs.FS) http.Handler {
	fileServer := http.FileServer(http.FS(fsys))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/")
		if path == "" {
			path = "index.html"
		}
		if strings.HasPrefix(path, "api/") {
			http.NotFound(w, r)
			return
		}
		if _, err := fs.Stat(fsys, path); err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				http.Error(w, "internal server error", http.StatusInternalServerError)
				return
			}
			clone := r.Clone(r.Context())
			clone.URL.Path = "/"
			fileServer.ServeHTTP(w, clone)
			return
		}
		fileServer.ServeHTTP(w, r)
	})
}
