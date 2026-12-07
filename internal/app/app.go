package app

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"time"

	"joon/internal/adapter/inbound/http"
	"joon/internal/adapter/outbound/sqlite"
	"joon/internal/platform/config"
	"joon/internal/platform/system"
	"joon/internal/platform/telemetry"
	"joon/internal/usecase/command"
	"joon/internal/usecase/query"
	"joon/web"
)

// Run is the composition root: it wires all layers and manages the process
// lifecycle (startup, serving and graceful shutdown).
func Run(ctx context.Context, cfg config.Config, logger *slog.Logger) error {
	shutdownTelemetry, err := telemetry.Setup(ctx, cfg.OTELServiceName, cfg.OTELEnabled)
	if err != nil {
		return err
	}
	defer func() {
		flushCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := shutdownTelemetry(flushCtx); err != nil {
			logger.Error("telemetry shutdown", "error", err)
		}
	}()

	db, err := sqlite.Open(cfg.DBPath, cfg.ReadPoolSize)
	if err != nil {
		return err
	}
	defer func() {
		if err := db.Close(); err != nil {
			logger.Error("database close", "error", err)
		}
	}()

	if err := sqlite.Migrate(ctx, db.Writer); err != nil {
		return err
	}

	repo := sqlite.NewRepo(db)
	authRepo := sqlite.NewAuthRepo(db)
	clock := system.Clock{}
	ids := system.UUIDGenerator{}

	if err := authRepo.DeleteExpired(ctx, time.Now()); err != nil {
		logger.Warn("cleanup expired sessions", "error", err)
	}

	authEnabled := cfg.TelegramEnabled()

	listQuery := query.NewListTasks(repo)
	createCmd := command.NewCreateTask(repo, clock, ids)
	updateCmd := command.NewUpdateTask(repo, clock)
	deleteCmd := command.NewDeleteTask(repo)

	server := httpadapter.NewServer(listQuery, createCmd, updateCmd, deleteCmd)
	authHandler := httpadapter.NewAuthHandler(
		authRepo, authRepo,
		cfg.TelegramBotToken, cfg.TelegramBotUsername,
		cfg.SessionTTL, authEnabled, logger,
	)
	logger.Info("telegram auth", "enabled", authEnabled)

	webFS, err := fs.Sub(web.Dist, "dist")
	if err != nil {
		return err
	}

	handler := httpadapter.NewRouter(httpadapter.RouterConfig{
		Server:      server,
		Auth:        authHandler,
		Sessions:    authRepo,
		AuthEnabled: authEnabled,
		Logger:      logger,
		WebFS:       webFS,
		Ready: func(ctx context.Context) error {
			return db.Reader.PingContext(ctx)
		},
		MaxBodyBytes: cfg.MaxBodyBytes,
	})

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           handler,
		ReadHeaderTimeout: cfg.ReadHeaderTimeout,
		ReadTimeout:       cfg.ReadTimeout,
		WriteTimeout:      cfg.WriteTimeout,
		IdleTimeout:       cfg.IdleTimeout,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("http server listening", "addr", srv.Addr)
		if serveErr := srv.ListenAndServe(); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			errCh <- serveErr
			return
		}
		errCh <- nil
	}()

	select {
	case <-ctx.Done():
		logger.Info("shutdown signal received")
	case serveErr := <-errCh:
		if serveErr != nil {
			return serveErr
		}
		return nil
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("http server shutdown", "error", err)
	}
	logger.Info("http server stopped")
	return nil
}
