package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/nodahub/nodahub/internal/model"
)

// SendTelegram never returns a transport or parsing error containing the request URL.
func SendTelegram(ctx context.Context, client *http.Client, c model.TelegramConfig, text string) error {
	base := strings.TrimRight(c.APIBase, "/")
	if base == "" {
		base = "https://api.telegram.org"
	}
	data, err := json.Marshal(map[string]any{"chat_id": c.ChatID, "text": text, "disable_web_page_preview": true})
	if err != nil {
		return errors.New("invalid Telegram message")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/bot"+url.PathEscape(c.BotToken)+"/sendMessage", bytes.NewReader(data))
	if err != nil {
		return errors.New("invalid Telegram request")
	}
	req.Header.Set("Content-Type", "application/json")
	if client == nil {
		client = http.DefaultClient
	}
	// The token is part of the URL. Do not follow redirects or forward a Referer.
	sender := *client
	sender.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := sender.Do(req)
	if err != nil {
		return errors.New("Telegram request failed")
	}
	defer resp.Body.Close()
	var result struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&result); err != nil {
		return fmt.Errorf("invalid Telegram response (HTTP %d)", resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || !result.OK {
		description := result.Description
		if c.BotToken != "" {
			for _, secret := range []string{c.BotToken, url.PathEscape(c.BotToken), url.QueryEscape(c.BotToken)} {
				description = strings.ReplaceAll(description, secret, "[redacted]")
			}
		}
		return fmt.Errorf("Telegram rejected message (HTTP %d): %s", resp.StatusCode, description)
	}
	return nil
}
