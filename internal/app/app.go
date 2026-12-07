package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"joon/internal/adapter/inbound/http"
	"joon/internal/adapter/outbound/sqlite"
	"joon/internal/adapter/outbound/telegram"
	"joon/internal/platform/config"
	"joon/internal/platform/system"
	"joon/internal/platform/telemetry"
	"joon/internal/usecase/command"
	"joon/internal/usecase/query"
	"joon/internal/usecase/reminder"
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
	scheduleCmd := command.NewUpdateTaskSchedule(repo, clock)
	deleteCmd := command.NewDeleteTask(repo)

	server := httpadapter.NewServer(listQuery, createCmd, updateCmd, scheduleCmd, deleteCmd)
	authHandler := httpadapter.NewAuthHandler(
		authRepo, authRepo,
		cfg.TelegramBotToken, cfg.TelegramBotUsername,
		cfg.SessionTTL, authEnabled, logger,
	)
	logger.Info("telegram auth", "enabled", authEnabled)

	if err := authRepo.DeleteExpiredConnectTokens(ctx, time.Now()); err != nil {
		logger.Warn("cleanup connect tokens", "error", err)
	}

	var notificationsHandler *httpadapter.NotificationHandler
	var telegramWebhook *httpadapter.TelegramWebhookHandler
	if authEnabled {
		bot := telegram.NewBot(cfg.TelegramBotToken)
		webhookSecret := cfg.TelegramWebhookSecret
		if webhookSecret == "" {
			sum := sha256.Sum256([]byte(cfg.TelegramBotToken))
			webhookSecret = hex.EncodeToString(sum[:])
		}
		notificationsHandler = httpadapter.NewNotificationHandler(authRepo, authRepo, cfg.TelegramBotUsername)
		telegramWebhook = httpadapter.NewTelegramWebhookHandler(authRepo, authRepo, bot, webhookSecret, logger)

		if cfg.PublicBaseURL != "" {
			webhookURL := strings.TrimRight(cfg.PublicBaseURL, "/") + "/api/v1/telegram/webhook"
			setCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			if err := bot.SetWebhook(setCtx, webhookURL, webhookSecret); err != nil {
				logger.Warn("register telegram webhook", "error", err, "url", webhookURL)
			} else {
				logger.Info("telegram webhook registered", "url", webhookURL)
			}
			cancel()
		}

		notifyDue := reminder.NewNotifyDue(
			repo, bot, clock, logger, strings.TrimRight(cfg.PublicBaseURL, "/"),
		)
		go runReminderLoop(ctx, notifyDue, logger)
	}

	webFS, err := fs.Sub(web.Dist, "dist")
	if err != nil {
		return err
	}

	handler := httpadapter.NewRouter(httpadapter.RouterConfig{
		Server:          server,
		Auth:            authHandler,
		Notifications:   notificationsHandler,
		TelegramWebhook: telegramWebhook,
		Sessions:        authRepo,
		AuthEnabled:     authEnabled,
		Logger:          logger,
		WebFS:           webFS,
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

// runReminderLoop periodically scans for reached deadlines and delivers
// Telegram reminders until the process context is cancelled.
func runReminderLoop(ctx context.Context, notify *reminder.NotifyDue, logger *slog.Logger) {
	const interval = 30 * time.Second
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		sent, err := notify.Handle(ctx)
		switch {
		case err != nil && ctx.Err() == nil:
			logger.Warn("reminder pass failed", "error", err)
		case sent > 0:
			logger.Info("task reminders sent", "count", sent)
		}

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
