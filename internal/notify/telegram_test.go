package notify

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/orbishub/orbishub/internal/model"
)

func TestSendTelegram(t *testing.T) {
	const token = "12345:testing-secret"
	for _, tc := range []struct {
		name    string
		status  int
		reply   string
		wantErr bool
	}{
		{"ok", 200, `{"ok":true}`, false},
		{"api-error", 200, fmt.Sprintf(`{"ok":false,"description":"bad token %s (%s)"}`, token, url.QueryEscape(token)), true},
		{"http-error", 401, `{"ok":true}`, true},
		{"invalid-response", 200, token, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mock := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "POST" || r.URL.Path != "/api/bot"+token+"/sendMessage" || r.Header.Get("Content-Type") != "application/json" {
					t.Error("unexpected Telegram request")
				}
				var msg struct {
					ChatID    string `json:"chat_id"`
					Text      string `json:"text"`
					NoPreview bool   `json:"disable_web_page_preview"`
				}
				if err := json.NewDecoder(r.Body).Decode(&msg); err != nil || msg.ChatID != "-42" || msg.Text != "test text" || !msg.NoPreview {
					t.Errorf("message %+v, error %v", msg, err)
				}
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.reply)
			}))
			defer mock.Close()
			config := model.TelegramConfig{APIBase: mock.URL + "/api/", BotToken: token, ChatID: "-42"}
			err := SendTelegram(context.Background(), mock.Client(), config, "test text")
			if (err != nil) != tc.wantErr {
				t.Fatalf("error=%v, wantErr=%t", err, tc.wantErr)
			}
			if err != nil && (strings.Contains(err.Error(), token) || strings.Contains(err.Error(), url.QueryEscape(token))) {
				t.Fatal("response error exposed token")
			}
			mock.Close()
			err = SendTelegram(context.Background(), mock.Client(), config, "test text")
			if err == nil || strings.Contains(err.Error(), token) || strings.Contains(err.Error(), url.QueryEscape(token)) {
				t.Fatal("transport error exposed token or was missing")
			}
		})
	}
}
