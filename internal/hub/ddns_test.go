package hub

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/orbishub/orbishub/internal/model"
)

func TestDDNSCloudflareUpsert(t *testing.T) {
	var created, updated bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/zones") && !strings.Contains(r.URL.Path, "dns_records"):
			if r.URL.Query().Get("name") == "example.com" {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"success": true,
					"result":  []map[string]any{{"id": "z1", "name": "example.com"}},
				})
			} else {
				_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": []any{}})
			}
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/dns_records"):
			if !created {
				_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": []any{}})
			} else {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"success": true,
					"result":  []map[string]any{{"id": "r1", "content": "203.0.113.1", "proxied": false}},
				})
			}
		case r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/dns_records"):
			created = true
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true})
		case r.Method == http.MethodPut && strings.Contains(r.URL.Path, "/dns_records/r1"):
			updated = true
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true})
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()

	ep := ddnsEndpoints{Cloudflare: srv.URL}
	creds := map[string]string{"CF_DNS_API_TOKEN": "tok-123"}
	if err := upsertDNSRecord(context.Background(), srv.Client(), ep, "cloudflare", creds, "home.example.com", "A", "203.0.113.1"); err != nil {
		t.Fatalf("create failed: %v", err)
	}
	if !created {
		t.Fatal("expected Cloudflare DNS record creation")
	}
	if err := upsertDNSRecord(context.Background(), srv.Client(), ep, "cloudflare", creds, "home.example.com", "A", "203.0.113.2"); err != nil {
		t.Fatalf("update failed: %v", err)
	}
	if !updated {
		t.Fatal("expected Cloudflare DNS record update")
	}
}

func TestDDNSAliDNSAndDNSPodUpsert(t *testing.T) {
	var aliAdded, podCreated bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Query().Get("Action") == "DescribeDomains":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"Domains": map[string]any{"Domain": []map[string]any{{"DomainName": "example.org"}}},
			})
		case r.URL.Query().Get("Action") == "DescribeDomainRecords":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"DomainRecords": map[string]any{"Record": []any{}},
			})
		case r.URL.Query().Get("Action") == "AddDomainRecord":
			aliAdded = true
			_ = json.NewEncoder(w).Encode(map[string]any{"RecordId": "100"})
		case r.URL.Path == "/Domain.List":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":  map[string]any{"code": "1"},
				"domains": []map[string]any{{"name": "example.net"}},
			})
		case r.URL.Path == "/Record.List":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":  map[string]any{"code": "10"},
				"records": []any{},
			})
		case r.URL.Path == "/Record.Create":
			podCreated = true
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": map[string]any{"code": "1"},
			})
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()

	ep := ddnsEndpoints{AliDNS: srv.URL, DNSPod: srv.URL}
	if err := upsertDNSRecord(context.Background(), srv.Client(), ep, "alidns", map[string]string{
		"access_key_id": "id", "access_key_secret": "sec",
	}, "home.example.org", "A", "198.51.100.7"); err != nil {
		t.Fatalf("AliDNS failed: %v", err)
	}
	if !aliAdded {
		t.Fatal("expected AliDNS AddDomainRecord")
	}
	if err := upsertDNSRecord(context.Background(), srv.Client(), ep, "dnspod", map[string]string{
		"login_token": "12345,abcdef",
	}, "home.example.net", "AAAA", "2001:db8::7"); err != nil {
		t.Fatalf("DNSPod failed: %v", err)
	}
	if !podCreated {
		t.Fatal("expected DNSPod Record.Create")
	}
}

func TestTelegramDDNSAndCertEvents(t *testing.T) {
	var sent atomic.Int32
	s := notificationServer(t, func(w http.ResponseWriter, r *http.Request) {
		sent.Add(1)
		fmt.Fprint(w, `{"ok":true}`)
	})

	node := model.Node{
		ID:   7,
		Name: "Home-ISP",
		DDNS: &model.NodeDDNSConfig{Enabled: true, Mode: "dns_record", RecordDomain: "home.example.com"},
	}
	if !<-s.notifyDDNSChange(node, "198.51.100.1", "", "198.51.100.2", "") {
		t.Fatal("expected ddns_change notification to succeed")
	}
	if !<-s.notifyDDNSError(node, "Cloudflare API HTTP 500") {
		t.Fatal("expected ddns_error notification to succeed")
	}
	if !<-s.notifyEvent("cert_renew_failed", "cert:9", "OrbisHub certificate renewal failed", "renewal failed", time.Hour) {
		t.Fatal("expected cert_renew_failed notification to succeed")
	}
	if sent.Load() != 3 {
		t.Fatalf("expected 3 Telegram deliveries, got %d", sent.Load())
	}
	logs, err := s.store.NotificationLogs(10)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, l := range logs {
		seen[l.EventType] = true
	}
	for _, want := range []string{"ddns_change", "ddns_error", "cert_renew_failed"} {
		if !seen[want] {
			t.Fatalf("expected notification event %q in %+v", want, seen)
		}
	}

	// Disabling ddns_alert and cert_alert suppresses further alerts.
	m, err := s.store.GetAll()
	if err != nil {
		t.Fatal(err)
	}
	m.Telegram.Events.DDNSAlert = false
	m.Telegram.Events.CertAlert = false
	if err := s.store.SetManyWithProbeChanges(m, nil); err != nil {
		t.Fatal(err)
	}
	if <-s.notifyEvent("ddns_change", "node:8", "changed", "ip changed", 0) {
		t.Fatal("disabled ddns_alert should not send")
	}
	if <-s.notifyEvent("cert_renew_failed", "cert:10", "failed", "cert failed", 0) {
		t.Fatal("disabled cert_alert should not send")
	}
}
