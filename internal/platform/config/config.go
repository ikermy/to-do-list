package config

import (
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config is the fully validated application configuration.
type Config struct {
	Port      string
	DBPath    string
	LogLevel  slog.Level
	LogFormat string

	OTELEnabled     bool
	OTELServiceName string

	TelegramBotToken      string
	TelegramBotUsername   string
	AuthRequired          bool
	SessionTTL            time.Duration
	PublicBaseURL         string
	TelegramWebhookSecret string

	ShutdownTimeout   time.Duration
	ReadPoolSize      int
	MaxBodyBytes      int64
	ReadHeaderTimeout time.Duration
	ReadTimeout       time.Duration
	WriteTimeout      time.Duration
	IdleTimeout       time.Duration
}

// Load reads configuration from the environment, applying safe defaults. A local
// .env file (path from ENV_FILE, default ".env") is loaded first and does not
// override variables that are already set in the environment.
func Load() (Config, error) {
	envFile := os.Getenv("ENV_FILE")
	if envFile == "" {
		envFile = ".env"
	}
	if err := loadDotEnv(envFile); err != nil {
		return Config{}, fmt.Errorf("load %s: %w", envFile, err)
	}

	cfg := Config{
		Port:                  envString("PORT", "8080"),
		DBPath:                envString("DB_PATH", "./data/app.db"),
		LogFormat:             strings.ToLower(envString("LOG_FORMAT", "json")),
		OTELEnabled:           envBool("OTEL_ENABLED", false),
		OTELServiceName:       envString("OTEL_SERVICE_NAME", "joon"),
		TelegramBotToken:      os.Getenv("TELEGRAM_BOT_TOKEN"),
		TelegramBotUsername:   normalizeBotUsername(envString("TELEGRAM_BOT_USERNAME", "")),
		AuthRequired:          envBool("AUTH_REQUIRED", true),
		SessionTTL:            envDuration("SESSION_TTL", 720*time.Hour),
		PublicBaseURL:         envString("PUBLIC_BASE_URL", ""),
		TelegramWebhookSecret: os.Getenv("TELEGRAM_WEBHOOK_SECRET"),
		ShutdownTimeout:       envDuration("SHUTDOWN_TIMEOUT", 10*time.Second),
		ReadPoolSize:          envInt("READ_POOL_SIZE", 4),
		MaxBodyBytes:          envInt64("MAX_BODY_BYTES", 64<<10),
		ReadHeaderTimeout:     envDuration("READ_HEADER_TIMEOUT", 5*time.Second),
		ReadTimeout:           envDuration("READ_TIMEOUT", 15*time.Second),
		WriteTimeout:          envDuration("WRITE_TIMEOUT", 15*time.Second),
		IdleTimeout:           envDuration("IDLE_TIMEOUT", 60*time.Second),
	}

	if cfg.LogFormat != "json" && cfg.LogFormat != "text" {
		return Config{}, fmt.Errorf("LOG_FORMAT must be json or text, got %q", cfg.LogFormat)
	}

	var level slog.Level
	if err := level.UnmarshalText([]byte(envString("LOG_LEVEL", "info"))); err != nil {
		return Config{}, fmt.Errorf("LOG_LEVEL: %w", err)
	}
	cfg.LogLevel = level

	if cfg.ReadPoolSize < 1 {
		return Config{}, fmt.Errorf("READ_POOL_SIZE must be >= 1")
	}
	if cfg.MaxBodyBytes < 1 {
		return Config{}, fmt.Errorf("MAX_BODY_BYTES must be >= 1")
	}
	return cfg, nil
}

// TelegramEnabled reports whether the Telegram Login Widget is configured.
// When false, the application runs in the single-user (guest) mode.
func (c Config) TelegramEnabled() bool {
	return c.TelegramBotToken != ""
}

// normalizeBotUsername trims whitespace and a leading "@" so the value can be
// used directly by the Telegram Login Widget and t.me deep links.
func normalizeBotUsername(v string) string {
	return strings.TrimPrefix(strings.TrimSpace(v), "@")
}

func envString(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(v)
	if err != nil {
		return fallback
	}
	return parsed
}

func envInt(key string, fallback int) int {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return parsed
}

func envInt64(key string, fallback int64) int64 {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return fallback
	}
	parsed, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return fallback
	}
	return parsed
}

func envDuration(key string, fallback time.Duration) time.Duration {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return fallback
	}
	parsed, err := time.ParseDuration(v)
	if err != nil {
		return fallback
	}
	return parsed
}
