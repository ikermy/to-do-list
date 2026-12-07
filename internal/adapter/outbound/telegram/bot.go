package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"joon/internal/domain"
)

const defaultBaseURL = "https://api.telegram.org"

// Bot is a minimal Telegram Bot API client implementing domain.Notifier.
type Bot struct {
	token   string
	baseURL string
	client  *http.Client
}

var _ domain.Notifier = (*Bot)(nil)

// NewBot constructs a Bot using the public Bot API.
func NewBot(token string) *Bot {
	return NewBotWithBaseURL(token, defaultBaseURL)
}

// NewBotWithBaseURL allows overriding the API base URL (used in tests).
func NewBotWithBaseURL(token, baseURL string) *Bot {
	return &Bot{
		token:   token,
		baseURL: baseURL,
		client:  &http.Client{Timeout: 10 * time.Second},
	}
}

// SendMessage sends a plain text message to a chat.
func (b *Bot) SendMessage(ctx context.Context, chatID int64, text string) error {
	return b.call(ctx, "sendMessage", map[string]any{
		"chat_id":                  chatID,
		"text":                     text,
		"disable_web_page_preview": true,
	})
}

// SetWebhook registers the webhook URL and secret token.
func (b *Bot) SetWebhook(ctx context.Context, url, secret string) error {
	return b.call(ctx, "setWebhook", map[string]any{
		"url":             url,
		"secret_token":    secret,
		"allowed_updates": []string{"message"},
	})
}

func (b *Bot) call(ctx context.Context, method string, payload any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal %s payload: %w", method, err)
	}

	endpoint := b.baseURL + "/bot" + b.token + "/" + method
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build %s request: %w", method, err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := b.client.Do(req)
	if err != nil {
		return fmt.Errorf("call %s: %w", method, err)
	}
	defer func() { _ = resp.Body.Close() }()

	var result struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result); err != nil {
		return fmt.Errorf("decode %s response: %w", method, err)
	}
	if !result.OK {
		if result.Description != "" {
			return fmt.Errorf("telegram %s: %s", method, result.Description)
		}
		return fmt.Errorf("telegram %s failed with status %d", method, resp.StatusCode)
	}
	return nil
}
