package hub

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/orbishub/orbishub/internal/model"
)

func TestWarpRegisterAndParseConf(t *testing.T) {
	peerPub := base64.StdEncoding.EncodeToString(make([]byte, 32))
	clientID := base64.StdEncoding.EncodeToString([]byte{12, 34, 56})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]any
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode body: %v", err)
			w.WriteHeader(400)
			return
		}
		if req["key"] == "" {
			t.Errorf("expected generated public key")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "dev-123",
			"config": map[string]any{
				"client_id": clientID,
				"peers": []map[string]any{{
					"public_key": peerPub,
					"endpoint":   map[string]any{"host": "engage.cloudflareclient.com:2408"},
				}},
				"interface": map[string]any{
					"addresses": map[string]any{"v4": "172.16.0.2", "v6": "2606:4700:110::1"},
				},
			},
		})
	}))
	defer srv.Close()

	res, err := registerCloudflareWARP(context.Background(), srv.Client(), srv.URL)
	if err != nil {
		t.Fatalf("register WARP failed: %v", err)
	}
	if res.WGPeerPubKey != peerPub || res.WGEndpoint != "engage.cloudflareclient.com:2408" || len(res.WGReserved) != 3 || res.WGReserved[0] != 12 || len(res.WGLocalAddrs) != 2 {
		t.Fatalf("unexpected WARP result: %+v", res)
	}

	conf := `
[Interface]
PrivateKey = ` + res.WGPrivateKey + `
Address = 172.16.0.2/32, 2606:4700:110::1/128
MTU = 1360
Reserved = 12, 34, 56

[Peer]
PublicKey = ` + peerPub + `
Endpoint = engage.cloudflareclient.com:2408
`
	parsed, err := ParseWireGuardConf(conf)
	if err != nil {
		t.Fatalf("ParseWireGuardConf failed: %v", err)
	}
	if parsed.WGMTU != 1360 || len(parsed.WGReserved) != 3 || parsed.WGReserved[2] != 56 {
		t.Fatalf("unexpected parsed conf: %+v", parsed)
	}
}

func TestValidateAdvancedRouting(t *testing.T) {
	key := base64.StdEncoding.EncodeToString(make([]byte, 32))
	r := &model.NodeRouting{
		IPStrategy:   "prefer_ipv4",
		CustomDNS:    []string{"1.1.1.1", "8.8.8.8:53", "https://dns.google/dns-query", "tls://1.1.1.1:853"},
		BlockDomains: []string{"ads.example.com", "tracker.test."},
		Unlock: &model.NodeUnlockConfig{
			Enabled: true, Type: "socks5", Mode: "rules", Server: "127.0.0.1", Port: 1080, RulePresets: []string{"ai"},
		},
		ExtraUnlocks: []model.NodeUnlockConfig{{
			Name: "WARP Streaming", Enabled: true, Type: "wireguard", Mode: "rules",
			WGPrivateKey: key, WGPeerPubKey: key, WGEndpoint: "engage.cloudflareclient.com:2408",
			WGLocalAddrs: []string{"172.16.0.2/32"}, RulePresets: []string{"streaming"},
		}},
	}
	if err := validateRouting(r); err != nil {
		t.Fatalf("expected valid routing, got: %v", err)
	}
	bad := *r
	bad.IPStrategy = "ipv5"
	if err := validateRouting(&bad); err == nil {
		t.Fatal("expected invalid IP strategy to fail")
	}
	badDNS := *r
	badDNS.CustomDNS = []string{"not-a-dns"}
	if err := validateRouting(&badDNS); err == nil {
		t.Fatal("expected invalid DNS to fail")
	}
	badExtra := *r
	badExtra.ExtraUnlocks = []model.NodeUnlockConfig{{
		Enabled: true, Type: "socks5", Mode: "all", Server: "127.0.0.1", Port: 1080,
	}}
	if err := validateRouting(&badExtra); err == nil {
		t.Fatal("expected extra unlock all mode to fail")
	}
}
