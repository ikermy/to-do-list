package httpadapter

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"joon/internal/domain"
)

const telegramMaxAuthAge = time.Hour

// AuthHandler serves the Telegram login callback and session endpoints.
type AuthHandler struct {
	users       domain.UserRepository
	sessions    domain.SessionRepository
	botToken    string
	botUsername string
	ttl         time.Duration
	authEnabled bool
	logger      *slog.Logger
	now         func() time.Time
}

// NewAuthHandler constructs an AuthHandler.
func NewAuthHandler(
	users domain.UserRepository,
	sessions domain.SessionRepository,
	botToken, botUsername string,
	sessionTTL time.Duration,
	authEnabled bool,
	logger *slog.Logger,
) *AuthHandler {
	return &AuthHandler{
		users:       users,
		sessions:    sessions,
		botToken:    botToken,
		botUsername: botUsername,
		ttl:         sessionTTL,
		authEnabled: authEnabled,
		logger:      logger,
		now:         time.Now,
	}
}

type meUser struct {
	ID         string `json:"id"`
	TelegramID int64  `json:"telegramId"`
	Username   string `json:"username,omitempty"`
	FirstName  string `json:"firstName,omitempty"`
	LastName   string `json:"lastName,omitempty"`
	PhotoURL   string `json:"photoUrl,omitempty"`
}

type meResponse struct {
	AuthEnabled            bool    `json:"authEnabled"`
	Authenticated          bool    `json:"authenticated"`
	NotificationsConnected bool    `json:"notificationsConnected"`
	TelegramBotUsername    string  `json:"telegramBotUsername,omitempty"`
	User                   *meUser `json:"user,omitempty"`
}

// Me reports the current authentication state to the SPA.
func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	resp := meResponse{
		AuthEnabled:         h.authEnabled,
		TelegramBotUsername: h.botUsername,
	}

	if !h.authEnabled {
		resp.Authenticated = true
		resp.User = &meUser{ID: string(domain.GuestUserID), FirstName: "Guest"}
		writeJSON(w, resp)
		return
	}

	actor, ok := ActorFrom(r.Context())
	if !ok {
		resp.Authenticated = false
		writeJSON(w, resp)
		return
	}

	user, err := h.users.GetByID(r.Context(), actor)
	if err != nil {
		resp.Authenticated = false
		writeJSON(w, resp)
		return
	}

	resp.Authenticated = true
	resp.NotificationsConnected = user.NotificationsEnabled && user.TelegramChatID != 0
	resp.User = toMeUser(user)
	writeJSON(w, resp)
}

// TelegramCallback verifies widget data, upserts the user and starts a session.
func (h *AuthHandler) TelegramCallback(w http.ResponseWriter, r *http.Request) {
	if !h.authEnabled {
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}

	tgUser, err := verifyTelegramAuth(r.URL.Query(), h.botToken, h.now())
	if err != nil {
		h.logger.Warn("telegram authentication rejected", "error", err)
		http.Redirect(w, r, "/?auth_error=1", http.StatusFound)
		return
	}

	now := h.now().UTC()
	user := &domain.User{
		ID:         domain.UserID(uuid.NewString()),
		TelegramID: tgUser.ID,
		Username:   tgUser.Username,
		FirstName:  tgUser.FirstName,
		LastName:   tgUser.LastName,
		PhotoURL:   tgUser.PhotoURL,
		CreatedAt:  now,
	}
	stored, err := h.users.UpsertTelegramUser(r.Context(), user)
	if err != nil {
		h.logger.Error("upsert telegram user", "error", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	sessionID, err := randomToken()
	if err != nil {
		h.logger.Error("generate session token", "error", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	session := &domain.Session{
		ID:        sessionID,
		UserID:    stored.ID,
		ExpiresAt: now.Add(h.ttl),
		CreatedAt: now,
	}
	if err := h.sessions.Create(r.Context(), session); err != nil {
		h.logger.Error("create session", "error", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	setSessionCookie(w, r, sessionID, session.ExpiresAt, h.ttl)
	http.Redirect(w, r, "/", http.StatusFound)
}

// Logout removes the current session and clears the cookie.
func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(sessionCookieName); err == nil && cookie.Value != "" {
		if err := h.sessions.Delete(r.Context(), cookie.Value); err != nil {
			h.logger.Warn("delete session", "error", err)
		}
	}
	clearSessionCookie(w, r)
	w.WriteHeader(http.StatusNoContent)
}

type telegramUser struct {
	ID        int64
	FirstName string
	LastName  string
	Username  string
	PhotoURL  string
}

// verifyTelegramAuth validates the HMAC-SHA256 signature and freshness of the
// data returned by the Telegram Login Widget (legacy iframe flow).
func verifyTelegramAuth(values url.Values, botToken string, now time.Time) (telegramUser, error) {
	hash := values.Get("hash")
	if hash == "" || botToken == "" {
		return telegramUser{}, domain.ErrInvalidAuth
	}

	keys := make([]string, 0, len(values))
	for key := range values {
		if key == "hash" {
			continue
		}
		keys = append(keys, key)
	}
	sort.Strings(keys)

	var dataCheck strings.Builder
	for i, key := range keys {
		if i > 0 {
			dataCheck.WriteByte('\n')
		}
		dataCheck.WriteString(key)
		dataCheck.WriteByte('=')
		dataCheck.WriteString(values.Get(key))
	}

	secret := sha256.Sum256([]byte(botToken))
	mac := hmac.New(sha256.New, secret[:])
	mac.Write([]byte(dataCheck.String()))
	expected := hex.EncodeToString(mac.Sum(nil))

	if !hmac.Equal([]byte(expected), []byte(hash)) {
		return telegramUser{}, domain.ErrInvalidAuth
	}

	authDate, err := strconv.ParseInt(values.Get("auth_date"), 10, 64)
	if err != nil {
		return telegramUser{}, domain.ErrInvalidAuth
	}
	authTime := time.Unix(authDate, 0)
	if now.Sub(authTime) > telegramMaxAuthAge || authTime.After(now.Add(5*time.Minute)) {
		return telegramUser{}, domain.ErrInvalidAuth
	}

	id, err := strconv.ParseInt(values.Get("id"), 10, 64)
	if err != nil || id <= 0 {
		return telegramUser{}, domain.ErrInvalidAuth
	}

	return telegramUser{
		ID:        id,
		FirstName: values.Get("first_name"),
		LastName:  values.Get("last_name"),
		Username:  values.Get("username"),
		PhotoURL:  values.Get("photo_url"),
	}, nil
}

func toMeUser(user domain.User) *meUser {
	return &meUser{
		ID:         string(user.ID),
		TelegramID: user.TelegramID,
		Username:   user.Username,
		FirstName:  user.FirstName,
		LastName:   user.LastName,
		PhotoURL:   user.PhotoURL,
	}
}

func randomToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(value)
}
