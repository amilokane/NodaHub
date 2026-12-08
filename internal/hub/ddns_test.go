package hub

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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
