package httpadapter

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"joon/internal/domain"
)

func signTelegram(values url.Values, botToken string) string {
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
	return hex.EncodeToString(mac.Sum(nil))
}

func telegramValues(authDate int64) url.Values {
	return url.Values{
		"id":         {"42"},
		"first_name": {"Alice"},
		"username":   {"alice"},
		"auth_date":  {strconv.FormatInt(authDate, 10)},
	}
}

func TestVerifyTelegramAuth_Valid(t *testing.T) {
	const token = "123456:TEST-TOKEN"
	now := time.Unix(1_800_000_000, 0)

	values := telegramValues(now.Unix())
	values.Set("hash", signTelegram(values, token))

	user, err := verifyTelegramAuth(values, token, now)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if user.ID != 42 || user.FirstName != "Alice" || user.Username != "alice" {
		t.Fatalf("unexpected user: %+v", user)
	}
}

func TestVerifyTelegramAuth_Tampered(t *testing.T) {
	const token = "123456:TEST-TOKEN"
	now := time.Unix(1_800_000_000, 0)

	values := telegramValues(now.Unix())
	values.Set("hash", signTelegram(values, token))
	values.Set("first_name", "Mallory")

	if _, err := verifyTelegramAuth(values, token, now); !errors.Is(err, domain.ErrInvalidAuth) {
		t.Fatalf("tampered data accepted: %v", err)
	}
}

func TestVerifyTelegramAuth_Stale(t *testing.T) {
	const token = "123456:TEST-TOKEN"
	now := time.Unix(1_800_000_000, 0)

	values := telegramValues(now.Add(-25 * time.Hour).Unix())
	values.Set("hash", signTelegram(values, token))

	if _, err := verifyTelegramAuth(values, token, now); !errors.Is(err, domain.ErrInvalidAuth) {
		t.Fatalf("stale auth accepted: %v", err)
	}
}

func TestVerifyTelegramAuth_MissingHash(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	values := telegramValues(now.Unix())

	if _, err := verifyTelegramAuth(values, "token", now); !errors.Is(err, domain.ErrInvalidAuth) {
		t.Fatalf("missing hash accepted: %v", err)
	}
}
