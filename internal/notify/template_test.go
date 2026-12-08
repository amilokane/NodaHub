package notify

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/orbishub/orbishub/internal/model"
)

func TestSendTelegramHTML(t *testing.T) {
	var got struct {
		ChatID    string `json:"chat_id"`
		Text      string `json:"text"`
		ParseMode string `json:"parse_mode"`
		NoPreview bool   `json:"disable_web_page_preview"`
	}
	mock := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode body: %v", err)
		}
		fmt.Fprint(w, `{"ok":true}`)
	}))
	defer mock.Close()

	cfg := model.TelegramConfig{APIBase: mock.URL, BotToken: "123:abc", ChatID: "-1001"}
	if err := SendTelegramHTML(context.Background(), mock.Client(), cfg, "<b>测试</b>"); err != nil {
		t.Fatalf("SendTelegramHTML failed: %v", err)
	}
	if got.ParseMode != "HTML" || got.Text != "<b>测试</b>" || !got.NoPreview || got.ChatID != "-1001" {
		t.Fatalf("unexpected payload: %+v", got)
	}
}

func TestTemplatesEscapingAndFormatting(t *testing.T) {
	now := time.Date(2026, 12, 9, 2, 15, 0, 0, time.FixedZone("CST", 8*3600))
	if got := FormatBytes(85 * (1 << 30)); !strings.Contains(got, "GB") {
		t.Fatalf("unexpected FormatBytes: %s", got)
	}
	if got := ProgressBar(80, 10); got != "▓▓▓▓▓▓▓▓░░ 80.0%" {
		t.Fatalf("unexpected ProgressBar: %s", got)
	}
	if got := FormatDurationCN(4*time.Minute + 12*time.Second); got != "4 分 12 秒" {
		t.Fatalf("unexpected FormatDurationCN: %s", got)
	}
	if got := FormatRemainingCN(now.Add(5*24*time.Hour+3*time.Hour), now); got != "剩余 5 天 3 小时" {
		t.Fatalf("unexpected FormatRemainingCN: %s", got)
	}

	// Ensure user-controlled strings cannot inject raw HTML tags or unsafe links.
	msg := BuildDDNSError(7, "<script>alert(1)</script>", "a&b.example.com", "cloudflare", "bad <tag> & error", "javascript:alert(1)", now)
	if strings.Contains(msg.HTML, "<script>") || strings.Contains(msg.HTML, "javascript:") || !strings.Contains(msg.HTML, "&lt;script&gt;") {
		t.Fatalf("unsafe HTML rendered: %s", msg.HTML)
	}

	quotaMsg := BuildQuotaAlert("user", 12, "alice", 160<<30, 200<<30, 80, false, "https://hub.example.com", now)
	if !strings.Contains(quotaMsg.HTML, "<blockquote>") ||
		!strings.Contains(quotaMsg.HTML, "▓▓▓▓▓▓▓▓░░ 80.0%") ||
		!strings.Contains(quotaMsg.HTML, `href="https://hub.example.com/users"`) {
		t.Fatalf("unexpected quota card HTML: %s", quotaMsg.HTML)
	}

	previews := BuildPreviews(model.DefaultTelegramConfig(), "1.3.2", "https://hub.example.com", now)
	if len(previews) != 9 {
		t.Fatalf("expected 9 preview templates, got %d", len(previews))
	}
	for _, p := range previews {
		if p.EventType == "" || p.Label == "" || p.Title == "" || p.Summary == "" || !strings.Contains(p.HTML, "<blockquote>") {
			t.Fatalf("incomplete preview: %+v", p)
		}
	}
}
