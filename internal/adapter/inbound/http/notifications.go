package httpadapter

import (
	"crypto/subtle"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"joon/internal/domain"
)

const connectTokenTTL = 10 * time.Minute

// NotificationHandler manages the Telegram notification connection for the
// authenticated user.
type NotificationHandler struct {
	users       domain.UserRepository
	tokens      domain.ConnectTokenRepository
	botUsername string
	now         func() time.Time
}

// NewNotificationHandler constructs a NotificationHandler.
func NewNotificationHandler(users domain.UserRepository, tokens domain.ConnectTokenRepository, botUsername string) *NotificationHandler {
	return &NotificationHandler{users: users, tokens: tokens, botUsername: botUsername, now: time.Now}
}

// Connect returns a Telegram deep link with a one-time token.
func (h *NotificationHandler) Connect(w http.ResponseWriter, r *http.Request) {
	actor, ok := ActorFrom(r.Context())
	if !ok {
		writeProblem(w, newProblem(r.Context(), http.StatusUnauthorized, "unauthenticated", "Authentication required", "login required"))
		return
	}
	if h.botUsername == "" {
		writeProblem(w, newProblem(r.Context(), http.StatusServiceUnavailable, "unavailable", "Notifications unavailable", "telegram bot is not configured"))
		return
	}

	token, err := randomToken()
	if err != nil {
		writeProblem(w, newProblem(r.Context(), http.StatusInternalServerError, "internal", "Internal server error", ""))
		return
	}
	if err := h.tokens.CreateConnectToken(r.Context(), token, actor, h.now().Add(connectTokenTTL)); err != nil {
		writeProblem(w, newProblem(r.Context(), http.StatusInternalServerError, "internal", "Internal server error", ""))
		return
	}

	writeJSON(w, map[string]string{
		"url": "https://t.me/" + h.botUsername + "?start=" + token,
	})
}

// Disconnect turns notifications off for the authenticated user.
func (h *NotificationHandler) Disconnect(w http.ResponseWriter, r *http.Request) {
	actor, ok := ActorFrom(r.Context())
	if !ok {
		writeProblem(w, newProblem(r.Context(), http.StatusUnauthorized, "unauthenticated", "Authentication required", "login required"))
		return
	}
	if err := h.users.SetTelegramChat(r.Context(), actor, 0, false); err != nil {
		writeProblem(w, newProblem(r.Context(), http.StatusInternalServerError, "internal", "Internal server error", ""))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// TelegramWebhookHandler receives Bot API updates (e.g. /start <token>).
type TelegramWebhookHandler struct {
	tokens   domain.ConnectTokenRepository
	users    domain.UserRepository
	notifier domain.Notifier
	secret   string
	logger   *slog.Logger
	now      func() time.Time
}

// NewTelegramWebhookHandler constructs a TelegramWebhookHandler.
func NewTelegramWebhookHandler(
	tokens domain.ConnectTokenRepository,
	users domain.UserRepository,
	notifier domain.Notifier,
	secret string,
	logger *slog.Logger,
) *TelegramWebhookHandler {
	return &TelegramWebhookHandler{
		tokens:   tokens,
		users:    users,
		notifier: notifier,
		secret:   secret,
		logger:   logger,
		now:      time.Now,
	}
}

type telegramUpdate struct {
	Message *struct {
		Chat struct {
			ID   int64  `json:"id"`
			Type string `json:"type"`
		} `json:"chat"`
		Text string `json:"text"`
	} `json:"message"`
}

// ServeHTTP validates the webhook secret and handles /start <token>.
func (h *TelegramWebhookHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h.secret == "" || subtle.ConstantTimeCompare(
		[]byte(r.Header.Get("X-Telegram-Bot-Api-Secret-Token")),
		[]byte(h.secret),
	) != 1 {
		http.Error(w, "forbidden", http.StatusUnauthorized)
		return
	}

	var update telegramUpdate
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&update); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if update.Message == nil {
		w.WriteHeader(http.StatusOK)
		return
	}

	chat := update.Message.Chat
	if chat.Type != "" && chat.Type != "private" {
		h.reply(r, chat.ID, "Подключение доступно только в личном чате с ботом.")
		w.WriteHeader(http.StatusOK)
		return
	}

	fields := strings.Fields(strings.TrimSpace(update.Message.Text))
	if len(fields) < 2 || fields[0] != "/start" {
		h.reply(r, chat.ID, "Откройте приложение, нажмите «Подключить уведомления» и перейдите по ссылке.")
		w.WriteHeader(http.StatusOK)
		return
	}

	userID, err := h.tokens.ConsumeConnectToken(r.Context(), fields[1], h.now())
	if err != nil {
		h.reply(r, chat.ID, "Ссылка недействительна или истекла. Сгенерируйте новую в приложении.")
		w.WriteHeader(http.StatusOK)
		return
	}

	if err := h.users.SetTelegramChat(r.Context(), userID, chat.ID, true); err != nil {
		h.logger.Error("bind telegram chat", "error", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	h.reply(r, chat.ID, "✅ Уведомления подключены.")
	w.WriteHeader(http.StatusOK)
}

func (h *TelegramWebhookHandler) reply(r *http.Request, chatID int64, text string) {
	if h.notifier == nil {
		return
	}
	if err := h.notifier.SendMessage(r.Context(), chatID, text); err != nil {
		h.logger.Warn("send telegram reply", "error", err, "chat_id", chatID)
	}
}
