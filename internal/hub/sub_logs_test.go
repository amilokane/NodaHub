package hub_test

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/orbishub/orbishub/internal/config"
	"github.com/orbishub/orbishub/internal/db"
	"github.com/orbishub/orbishub/internal/hub"
	"github.com/orbishub/orbishub/internal/model"
)

func TestSubscriptionPullAudit(t *testing.T) {
	f := setup(t)
	u, err := f.store.CreateUser(model.User{Username: "subscriber", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	other, err := f.store.CreateUser(model.User{Username: "other", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	node, err := f.store.CreateNode(model.Node{Name: "edge", Enabled: true, Host: "example.org"})
	if err != nil {
		t.Fatal(err)
	}
	for i, cfg := range []string{`{}`, `{"transport":"xhttp"}`} {
		_, err := f.store.CreateInbound(model.Inbound{NodeID: node.ID, Enabled: true,
			KernelType: "xray", Name: fmt.Sprintf("edge-%d", i), Port: 443 + i, Protocol: "vless", ConfigJSON: cfg})
		if err != nil {
			t.Fatal(err)
		}
	}
	// The same database is accessed through each supported proxy configuration.
	trusted := hub.NewServer(config.HubConfig{TrustProxy: true}, f.store, nil)
	proxy := httptest.NewServer(trusted)
	t.Cleanup(func() { proxy.Close(); trusted.WS.Close() })
	pull := func(base, path, ua, xff, real string) {
		t.Helper()
		req, err := http.NewRequest("GET", base+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("User-Agent", ua)
		req.Header.Set("X-Forwarded-For", xff)
		req.Header.Set("X-Real-IP", real)
		res, err := f.client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != 200 {
			t.Fatalf("pull returned %d: %s (%v)", res.StatusCode, b, err)
		}
	}
	subPath := "/sub/" + u.SubToken
	pull(f.url, subPath, "Stash", "198.51.100.10", "198.51.100.11")
	pull(proxy.URL, subPath, "Hiddify/"+strings.Repeat("a", 247)+"中", " , 192.0.2.3, 2001:db8::1", "198.51.100.11")
	pull(proxy.URL, subPath+"?format=uri", "Stash", " , 2001:db8::1", "")
	pull(proxy.URL, "/api/public/sub/"+u.SubToken, "Browser", "", "203.0.113.3")
	f.request("GET", "/sub/unknown", "", 404, nil)
	path := fmt.Sprintf("/api/users/%d", u.ID)
	f.request("GET", path+"/pull-logs", "", 401, nil)
	f.login("first-password", 200)
	f.request("GET", path+"/pull-logs?range=2d", "", 400, nil)
	f.request("GET", path+"/pull-logs?limit=-1", "", 400, nil)
	f.request("GET", "/api/users/123456/pull-logs", "", 404, nil)

	now := time.Now()
	seed := func(user model.User, age time.Duration) {
		t.Helper()
		err := f.store.RecordSubPull(model.SubPullLog{UserID: user.ID, ClientIP: "192.0.2.99", Format: "uri", PulledAt: now.Add(-age).Unix()}, user.SubToken)
		if err != nil {
			t.Fatal(err)
		}
	}
	seed(u, 25*time.Hour)
	seed(u, 31*24*time.Hour)
	seed(other, 48*time.Hour)
	var h db.SubPullHistory
	f.request("GET", path+"/pull-logs", "", 200, &h)
	if h.UserID != u.ID || h.Range != "24h" || h.TotalPulls != 3 || h.UniqueIPs != 2 || len(h.Logs) != 3 {
		t.Fatalf("24h audit: %+v", h)
	}
	for i, want := range []struct {
		format string
		count  int
		ip     string
	}{{"uri", 2, "2001:db8::1"}, {"singbox", 1, "2001:db8::1"}, {"mihomo", 2, ""}} {
		log := h.Logs[i]
		if log.Format != want.format || log.UserID != u.ID || log.EndpointCount != want.count ||
			log.PulledAt <= 0 || (i > 0 && h.Logs[i-1].ID <= log.ID) {
			t.Fatalf("entry %d: %+v", i, log)
		}
		if want.ip == "" {
			if !net.ParseIP(log.ClientIP).IsLoopback() {
				t.Fatalf("direct request used forwarded address %q", log.ClientIP)
			}
		} else if log.ClientIP != want.ip {
			t.Fatalf("entry %d has IP %q, want %q", i, log.ClientIP, want.ip)
		}
	}
	if ua := h.Logs[1].UserAgent; len(ua) != 255 || !utf8.ValidString(ua) {
		t.Fatalf("invalid truncated agent %q (%d bytes)", ua, len(ua))
	}
	f.request("GET", path+"/pull-logs?range=7d&limit=1", "", 200, &h)
	if h.Range != "7d" || h.TotalPulls != 4 || h.UniqueIPs != 3 || len(h.Logs) != 1 || h.Logs[0].Format != "uri" {
		t.Fatalf("7d limited audit: %+v", h)
	}
	if err := f.store.RecordSubPull(model.SubPullLog{UserID: u.ID, Format: "portal", UserAgent: "Browser", PulledAt: now.Add(time.Minute).Unix()}, u.SubToken); err != nil {
		t.Fatal(err)
	}
	var users []model.User
	f.request("GET", "/api/users", "", 200, &users)
	if len(users) != 2 || users[0].LastPullUA != "Stash" || users[0].LastPullFormat != "uri" || users[1].LastPullFormat != "uri" || users[0].PullCount24h != 3 || users[0].UniqueIPs24h != 2 ||
		users[1].PullCount24h != 0 || users[1].UniqueIPs24h != 0 || users[0].LastPullAt == nil ||
		users[1].LastPullAt == nil || *users[1].LastPullAt != now.Add(-48*time.Hour).Unix() {
		t.Fatalf("list summaries: %+v", users)
	}
	var detail model.User
	f.request("GET", path, "", 200, &detail)
	if detail.LastPullUA != "Stash" || detail.LastPullFormat != "uri" || detail.PullCount24h != 3 || detail.UniqueIPs24h != 2 {
		t.Fatalf("user summary: %+v", detail)
	}
	if err := f.store.PruneSubPullLogs(now.Add(-30 * 24 * time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	var remaining int
	if err := f.store.DB.QueryRow("SELECT count(*) FROM sub_pull_logs WHERE user_id=?", u.ID).Scan(&remaining); err != nil || remaining != 5 {
		t.Fatal(remaining, err)
	}
}

func TestSubscriptionPullLogLimits(t *testing.T) {
	f := setup(t)
	u, err := f.store.CreateUser(model.User{Username: "many", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	f.login("first-password", 200)
	var users []model.User
	f.request("GET", "/api/users", "", 200, &users)
	if len(users) != 1 || users[0].LastPullAt != nil {
		t.Fatal("unexpected last pull for new user", users)
	}
	path := fmt.Sprintf("/api/users/%d/pull-logs", u.ID)
	var h db.SubPullHistory
	f.request("GET", path, "", 200, &h)
	if h.Logs == nil || len(h.Logs) != 0 || h.TotalPulls != 0 {
		t.Fatalf("empty history: %+v", h)
	}
	_, err = f.store.DB.Exec(`WITH RECURSIVE seq(n) AS (SELECT 1 UNION ALL SELECT n+1 FROM seq WHERE n<505)
		INSERT INTO sub_pull_logs(user_id,client_ip,format,pulled_at) SELECT ?, '192.0.2.1', 'uri', unixepoch() FROM seq`, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	for q, size := range map[string]int{"": 100, "?limit=510": 500} {
		f.request("GET", path+q, "", 200, &h)
		if h.TotalPulls != 505 || h.UniqueIPs != 1 || len(h.Logs) != size {
			t.Errorf("query %q: pulls %d, unique %d, rows %d", q, h.TotalPulls, h.UniqueIPs, len(h.Logs))
		}
	}
}
