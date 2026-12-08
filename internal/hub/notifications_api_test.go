package hub_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/orbishub/orbishub/internal/model"
)

func TestTelegramSettingsAndTestAPI(t *testing.T) {
	f := setup(t)
	f.request("POST", "/api/notifications/test", "", 401, nil)
	f.request("GET", "/api/notifications/logs", "", 401, nil)
	f.login("first-password", 200)
	f.request("POST", "/api/notifications/test", "", 400, nil)
	for _, draft := range []string{
		`{"enabled":true}`, `{"api_base":"ftp://invalid.test"}`, `{"api_base":"https://"}`,
		`{"api_base":"https://invalid.test/path with space"}`, `{"api_base":"https://invalid.test/\u0001"}`,
		`{"cooldown_minutes":0}`, `{"cooldown_minutes":1441}`, `{"latency_threshold_ms":9}`,
		`{"loss_threshold_pct":0}`, `{"loss_threshold_pct":101}`, `{"quota_threshold_pct":0}`, `{"quota_threshold_pct":101}`,
	} {
		f.request("PUT", "/api/settings", `{"telegram":`+draft+`}`, 400, nil)
	}
	const token = "1234:example-secret"
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, token) {
			fmt.Fprint(w, `{"ok":true}`)
			return
		}
		w.WriteHeader(401)
		fmt.Fprintf(w, `{"ok":false,"description":"invalid token at %s"}`, r.URL.Path)
	}))
	defer mock.Close()
	// Without a custom test client, SSRF/local API bases are rejected.
	f.request("POST", "/api/notifications/test", fmt.Sprintf(`{"bot_token":%q,"chat_id":"42","api_base":%q}`, token, mock.URL), 400, nil)
	f.request("PUT", "/api/settings", fmt.Sprintf(`{"telegram":{"bot_token":%q,"chat_id":"42","api_base":"https://169.254.169.254"}}`, token), 400, nil)
	f.s.SetNotificationClient(mock.Client())
	draft := fmt.Sprintf(`{"bot_token":%q,"chat_id":"42","api_base":%q}`, token, mock.URL)
	f.request("POST", "/api/notifications/test", draft, 200, nil)
	f.request("POST", "/api/notifications/test", "", 400, nil)
	var settings model.SystemSettings
	rawPut := f.request("PUT", "/api/settings", `{"default_theme":"dark","telegram":`+draft+`}`, 200, &settings)
	if strings.Contains(rawPut, token) || !settings.Telegram.BotTokenConfigured || settings.Telegram.BotToken != "" {
		t.Fatalf("bot_token leaked or configured flag missing: %s", rawPut)
	}
	f.request("PUT", "/api/settings", `{"telegram":{"enabled":true,"events":{"quota_alert":false}}}`, 200, nil)
	rawGet := f.request("PUT", "/api/settings", `{"github_proxy":"https://proxy.example"}`, 200, &settings)
	cfg := settings.Telegram
	if strings.Contains(rawGet, token) || settings.DefaultTheme != "dark" || !cfg.Enabled || cfg.BotToken != "" || !cfg.BotTokenConfigured || cfg.ChatID != "42" || cfg.APIBase != mock.URL ||
		cfg.CooldownMinutes != 30 || cfg.LatencyThresholdMs != 300 || cfg.LossThresholdPct != 30 || cfg.QuotaThresholdPct != 80 ||
		cfg.Events.QuotaAlert || !cfg.Events.HostOffline || !cfg.Events.LatencyAlert || !cfg.Events.ExpiryAlert {
		t.Fatal("partial update lost settings, defaults, or leaked bot_token")
	}
	// Empty bot_token in test payload reuses the persisted secret token.
	f.request("POST", "/api/notifications/test", "", 200, nil)
	f.request("POST", "/api/notifications/test", `{"bot_token":"","chat_id":"42"}`, 200, nil)
	const badToken = "999:bad-key"
	errBody := f.request("POST", "/api/notifications/test", `{"bot_token":"999:bad-key"}`, 502, nil)
	var logs []model.NotificationLog
	raw := f.request("GET", "/api/notifications/logs?limit=2", "", 200, &logs)
	if strings.Contains(raw, badToken) || strings.Contains(errBody, badToken) ||
		len(logs) != 2 || logs[0].Status != "failed" || logs[0].Error == "" || logs[1].Status != "sent" || logs[0].ID <= logs[1].ID ||
		logs[0].EventType != "test" || logs[0].TargetKey != "test" {
		t.Fatal("invalid test notification log or unredacted token")
	}
}
