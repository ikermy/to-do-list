package httpadapter

import (
	"context"
	"net/http"
	"strings"
	"time"

	"joon/internal/domain"
)

const (
	actorKey          contextKey = "actor_user_id"
	sessionCookieName string     = "session"
)

// ActorFrom returns the authenticated user id stored in ctx.
func ActorFrom(ctx context.Context) (domain.UserID, bool) {
	id, ok := ctx.Value(actorKey).(domain.UserID)
	return id, ok
}

// withSession attaches the request's user to the context, or the guest user
// when authentication is disabled.
func withSession(sessions domain.SessionRepository, authEnabled bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !authEnabled {
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), actorKey, domain.GuestUserID)))
			return
		}
		if sessions != nil {
			if cookie, err := r.Cookie(sessionCookieName); err == nil && cookie.Value != "" {
				if session, err := sessions.Get(r.Context(), cookie.Value); err == nil && time.Now().Before(session.ExpiresAt) {
					next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), actorKey, session.UserID)))
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

func isSecureRequest(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func setSessionCookie(w http.ResponseWriter, r *http.Request, value string, expires time.Time, ttl time.Duration) {
	// #nosec G124 -- Secure is derived from TLS / X-Forwarded-Proto; HttpOnly and SameSite are set.
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    value,
		Path:     "/",
		HttpOnly: true,
		Secure:   isSecureRequest(r),
		SameSite: http.SameSiteLaxMode,
		Expires:  expires,
		MaxAge:   int(ttl.Seconds()),
	})
}

func clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	// #nosec G124 -- Secure is derived from TLS / X-Forwarded-Proto; HttpOnly and SameSite are set.
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   isSecureRequest(r),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
	})
}
