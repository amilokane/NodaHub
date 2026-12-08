package sub

import (
	"encoding/base64"
	"encoding/json"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/orbishub/orbishub/internal/model"
	"gopkg.in/yaml.v3"
)

func TestExternalShareProtocols(t *testing.T) {
	if nodes, errs := ParseExternalURIs("ss://YWVzLTEyOC1nY206cHc@proxy.test:8388/?plugin=obfs-local#node"); len(nodes) != 0 || len(errs) != 1 {
		t.Fatal("unsupported SIP002 plugins must produce a per-line import error")
	}
	vmess := base64.StdEncoding.EncodeToString([]byte(`{"v":"2","ps":"vm","add":"vm.example","port":443,"id":"uid","net":"ws","host":"front.example","path":"/socket","tls":"tls","alpn":"h2,http/1.1","allowInsecure":true}`))
	legacy := base64.StdEncoding.EncodeToString([]byte("aes-256-gcm:p@ss:word@[2001:db8::1]:444"))
	auth := base64.RawURLEncoding.EncodeToString([]byte("aes-128-gcm:p@ss"))
	cases := []struct {
		line, protocol, host string
		port                 int
		config               model.ExternalNodeConfig
	}{
		{"vless://id@example.org:443?type=xhttp&security=reality&pbk=pk&sid=ab&fp=chrome&sni=front&path=%2Fa&host=cdn&mode=auto#alpha", "vless", "example.org", 443,
			model.ExternalNodeConfig{UUID: "id", Transport: "xhttp", Security: "reality", XHTTPPath: "/a", XHTTPHost: "cdn", XHTTPMode: "auto", RealityPublicKey: "pk", RealityShortID: "ab", Fingerprint: "chrome", SNI: "front"}},
		{"vless://id@example.org:444?security=tls&flow=xtls-rprx-vision", "vless", "example.org", 444,
			model.ExternalNodeConfig{UUID: "id", Transport: "tcp", Security: "tls", Flow: "xtls-rprx-vision"}},
		{"vmess://" + vmess, "vmess", "vm.example", 443, model.ExternalNodeConfig{UUID: "uid", Transport: "ws", WSHost: "front.example", WSPath: "/socket", Security: "tls", ALPN: []string{"h2", "http/1.1"}, Insecure: true}},
		{"trojan://p%40ss@example.org:8443?type=grpc&serviceName=rpc&sni=tls.example&allowInsecure=1#gateway", "trojan", "example.org", 8443,
			model.ExternalNodeConfig{Password: "p@ss", Transport: "grpc", GRPCServiceName: "rpc", Security: "tls", SNI: "tls.example", Insecure: true}},
		{"ss://" + auth + "@example.net:5555#sip002", "shadowsocks", "example.net", 5555, model.ExternalNodeConfig{SSMethod: "aes-128-gcm", Password: "p@ss", Transport: "tcp", Security: "none"}},
		{"ss://" + legacy + "#classic", "shadowsocks", "2001:db8::1", 444, model.ExternalNodeConfig{SSMethod: "aes-256-gcm", Password: "p@ss:word", Transport: "tcp", Security: "none"}},
		{"ss://2022-blake3-aes-128-gcm:abc%2Bdef%2Fghi%3D%3Afg%3D@[2001:db8::2]:5554/#modern", "shadowsocks", "2001:db8::2", 5554, model.ExternalNodeConfig{SSMethod: "2022-blake3-aes-128-gcm", Password: "abc+def/ghi=:fg=", Transport: "tcp", Security: "none"}},
		{"hy2://user:pass@example.org:443?obfs=salamander&obfs-password=obfuscated&upmbps=2&downmbps=10&insecure=1#hy2", "hysteria2", "example.org", 443,
			model.ExternalNodeConfig{Password: "user:pass", Transport: "udp", Security: "tls", Insecure: true, Hy2ObfsPass: "obfuscated", Hy2UpMbps: 2, Hy2DownMbps: 10}},
		{"hysteria2://pass@example.net:443", "hysteria2", "example.net", 443, model.ExternalNodeConfig{Password: "pass", Transport: "udp", Security: "tls"}},
		{"tuic://id:pass@example.net:443?congestion_control=bbr#relay", "tuic", "example.net", 443, model.ExternalNodeConfig{Password: "pass", UUID: "id", Transport: "udp", Security: "tls", TUICCongestion: "bbr"}},
		{"anytls://p%2F%40ss@example.com:443?insecure=1&alpn=h2#any", "anytls", "example.com", 443, model.ExternalNodeConfig{Password: "p/@ss", Transport: "tcp", Security: "tls", Insecure: true, ALPN: []string{"h2"}}},
	}
	for i, tc := range cases {
		t.Run(tc.protocol+strconv.Itoa(i), func(t *testing.T) {
			ns, errs := ParseExternalURIs(tc.line)
			if len(ns) != 1 || len(errs) != 0 {
				t.Fatalf("nodes %d, errors %v", len(ns), errs)
			}
			n := ns[0]
			var got model.ExternalNodeConfig
			if err := json.Unmarshal([]byte(n.ConfigJSON), &got); err != nil {
				t.Fatal(err)
			}
			if n.Host != tc.host || n.Port != tc.port || n.Protocol != tc.protocol || !n.Enabled || n.Name == "" || n.RawURI != tc.line || !reflect.DeepEqual(got, tc.config) {
				t.Fatalf("%#v; config %#v", n, got)
			}
			ep, err := ExternalNodeToEndpoint(n)
			if err != nil {
				t.Fatal(err)
			}
			back, errs := ParseExternalURIs(ep.URI())
			if len(back) != 1 || len(errs) != 0 || back[0].ConfigJSON != n.ConfigJSON || back[0].Name != n.Name || back[0].Host != tc.host || back[0].Port != tc.port || back[0].Protocol != tc.protocol {
				t.Fatalf("URI round trip: %v %v", back, errs)
			}
			for _, f := range []string{"mihomo", "singbox"} {
				body, count, err := RenderWithCount(f, []Endpoint{ep}, "")
				want := 1
				if f == "singbox" && got.Transport == "xhttp" {
					want = 0
				}
				if err != nil || count != want || count == 1 && !strings.Contains(string(body), tc.host) {
					t.Fatalf("%s %d %s %v", f, count, body, err)
				}
			}
		})
	}
}

func TestImportSubscriptionBase64AndErrors(t *testing.T) {
	content := "# comment\r\n\r\nanytls://p@example.org:443#流量🌏\r\nbad line\r\nvless://id@example.org:8443\r\n"
	tests := []string{content}
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		b := enc.EncodeToString([]byte(content))
		tests = append(tests, b[:30]+"\n"+b[30:])
	}
	for _, in := range tests {
		ns, errs := ParseExternalURIs(in)
		if len(ns) != 2 || ns[0].Name != "流量🌏" || ns[1].Port != 8443 || len(errs) != 1 || !strings.HasPrefix(errs[0], "line 4:") {
			t.Fatal(ns, errs)
		}
	}
	for _, invalid := range []string{
		"vmess://====", "http://example.org:443", "trojan://secret@:443", "trojan://secret@host", "vless://uuid@host:0", "anytls://secret@host:65536",
		"tuic://id@host:443", "ss://%%%%@host:443", "ss://" + base64.StdEncoding.EncodeToString([]byte("aes-128-gcm:secret")), "hy2://secret@host:443?upmbps=-1",
		"trojan://secret@host:443?invalid=%zz", "anytls://host:443",
	} {
		ns, errs := ParseExternalURIs(invalid)
		if len(ns) != 0 || len(errs) != 1 || strings.Contains(errs[0], "secret") {
			t.Fatal(invalid, ns, errs)
		}
	}
}

func TestExternalEndpointFromLegacyBackup(t *testing.T) {
	n := model.ExternalNode{Name: "renamed", Protocol: "trojan", Host: "edited.example",
		Port: 8443, ConfigJSON: " { } ", RawURI: "trojan://old%40password@original.example:443?sni=front.example#original"}
	ep, err := ExternalNodeToEndpoint(n)
	if err != nil || ep.Host != n.Host || ep.Port != n.Port || ep.Name != n.Name ||
		ep.Password != "old@password" || ep.Config.SNI != "front.example" {
		t.Fatal(ep, err)
	}
	n.ConfigJSON = `{"password":"current"}`
	ep, err = ExternalNodeToEndpoint(n)
	if err != nil || ep.Password != "current" || ep.Config.SNI != "" {
		t.Fatal(ep, err)
	}
}

func TestExportAllSkipsInvalidExternalNode(t *testing.T) {
	user := model.User{Enabled: true, UUID: "user", Policy: model.AccessPolicy{ExternalMode: "all"}}
	nodes := []model.Node{{ID: 1, Enabled: true, Host: "managed.example"}}
	inbounds := []model.Inbound{{ID: 1, NodeID: 1, Enabled: true, KernelType: "xray", Protocol: "vless", Port: 443}}
	good := model.ExternalNode{ID: 2, Enabled: true, Name: "good", Protocol: "trojan", Host: "good.example", Port: 443, ConfigJSON: `{"password":"ok"}`}
	bad := good
	bad.ID, bad.ConfigJSON = 1, "{"
	eps, err := ExportAll(user, nodes, inbounds, []model.ExternalNode{bad, good}, nil, time.Now())
	if err != nil || len(eps) != 2 || eps[0].Host != "managed.example" || eps[1].Host != good.Host || eps[1].Name != good.Name {
		t.Fatalf("endpoints %+v, error %v", eps, err)
	}
}

func TestExportAllPoliciesAndClientChain(t *testing.T) {
	now := time.Now()
	u := model.User{Enabled: true, UUID: "u"}
	ns := []model.Node{{ID: 1, Name: "host", Host: "entry.example", Enabled: true, Tags: []string{"paid"}}}
	in := model.Inbound{ID: 4, NodeID: 1, Name: "PROXY", KernelType: "xray", Protocol: "vless", Port: 443, Enabled: true}
	exts, errs := ParseExternalURIs("trojan://exit@exit.example:8443?allowInsecure=1#PROXY")
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	exts[0].ID, exts[0].Tags = 20, []string{"paid"}
	disabled := exts[0]
	disabled.ID, disabled.Enabled = 21, false
	exts = append(exts, disabled)
	relay := model.Relay{Name: "PROXY", Enabled: true, Mode: "client_chain", EntryInboundID: in.ID, ExitType: "external", ExitExternalID: &exts[0].ID}
	detour := relay
	detour.Mode = "server_detour"
	denied := relay
	denied.ExitExternalID = &disabled.ID
	relays := []model.Relay{relay, detour, denied}
	// By default (ExternalMode == ""), external nodes and external client_chain relays are strictly isolated.
	defaultEps, err := ExportAll(u, ns, []model.Inbound{in}, exts, relays, now)
	if err != nil || len(defaultEps) != 1 || defaultEps[0].Source != "managed" {
		t.Fatalf("expected default user to only receive managed node, got %+v (%v)", defaultEps, err)
	}

	u.Policy = model.AccessPolicy{ExternalMode: "all"}
	eps, err := ExportAll(u, ns, []model.Inbound{in}, exts, relays, now)
	if err != nil || len(eps) != 3 {
		t.Fatal(eps, err)
	}
	if eps[0].Source != "managed" || eps[1].Source != "external" || eps[2].Source != "relay" ||
		eps[2].DialerProxy != eps[0].Name || eps[0].Name != "PROXY-2" || eps[2].Name != "PROXY-4" ||
		eps[2].Host != "exit.example" || eps[2].Password != "exit" || !eps[2].Insecure {
		t.Fatal(eps)
	}
	for _, f := range []string{"mihomo", "singbox", "uri", "base64"} {
		body, n, err := RenderWithCount(f, eps, "")
		if err != nil {
			t.Fatal(err)
		}
		switch f {
		case "mihomo":
			var cfg struct{ Proxies []obj }
			if err := yaml.Unmarshal(body, &cfg); err != nil || n != 3 || len(cfg.Proxies) != 3 || cfg.Proxies[2]["dialer-proxy"] != eps[0].Name || cfg.Proxies[2]["skip-cert-verify"] != true {
				t.Fatal(cfg, err)
			}
		case "singbox":
			var cfg struct{ Outbounds []obj }
			if err := json.Unmarshal(body, &cfg); err != nil || n != 3 {
				t.Fatal(cfg, err)
			}
			idx := slices.IndexFunc(cfg.Outbounds, func(o obj) bool { return o["tag"] == eps[2].Name })
			if idx < 0 || cfg.Outbounds[idx]["detour"] != eps[0].Name || cfg.Outbounds[idx]["tls"].(obj)["insecure"] != true {
				t.Fatal(cfg.Outbounds)
			}
		default:
			if f == "base64" {
				body, err = base64.StdEncoding.DecodeString(string(body))
				if err != nil {
					t.Fatal(err)
				}
			}
			lines := strings.Split(string(body), "\n")
			if n != 2 || !slices.Equal(lines, []string{eps[0].URI(), eps[1].URI()}) || eps[2].URI() != "" {
				t.Fatal(n, lines)
			}
		}
	}
	subID1, subID2 := int64(101), int64(102)
	exts[0].SubscriptionID = &subID1
	for _, tc := range []struct {
		policy model.AccessPolicy
		count  int
	}{
		{model.AccessPolicy{Mode: "all"}, 1},                                                                              // default external_mode hides external
		{model.AccessPolicy{Mode: "all", ExternalMode: "all"}, 3},                                                         // managed + external + client_chain
		{model.AccessPolicy{Mode: "all", ExternalMode: "subscriptions", ExternalSubIDs: []int64{subID1}}, 3},              // matching subscription
		{model.AccessPolicy{Mode: "all", ExternalMode: "subscriptions", ExternalSubIDs: []int64{subID2}}, 1},              // non-matching subscription
		{model.AccessPolicy{Mode: "filtered", Tags: []string{"paid"}}, 1},                                                 // filtered managed only
		{model.AccessPolicy{Mode: "filtered", NodeIDs: []int64{1}, ExternalMode: "all"}, 3},                               // filtered managed + all external works together!
		{model.AccessPolicy{Mode: "filtered", Protocols: []string{"trojan"}, ExternalMode: "all"}, 1},                     // external only
		{model.AccessPolicy{Mode: "filtered", Tags: []string{"guest"}}, 0},                                                // neither matches
		{model.AccessPolicy{Mode: "filtered", NodeIDs: []int64{1}, Tags: []string{"paid"}}, 1},                            // managed only
		{model.AccessPolicy{Mode: "filtered", RequireNodeID: true, Tags: []string{"paid"}}, 1},                            // tag still matches managed node; external off
		{model.AccessPolicy{Mode: "filtered", RequireNodeID: true, Protocols: []string{"vless"}}, 0},                      // pruned node filter blocks managed; external off
		{model.AccessPolicy{Mode: "filtered", RequireNodeID: true, Protocols: []string{"vless"}, ExternalMode: "all"}, 1}, // pruned node filter blocks managed; external allowed
		{model.AccessPolicy{Mode: "filtered", RequireInboundID: true, Tags: []string{"paid"}}, 0},                         // pruned inbound filter
		{model.AccessPolicy{Mode: "filtered", InboundIDs: []int64{4}}, 1},                                                 // specific inbound
		{model.AccessPolicy{Mode: "filtered"}, 0},                                                                         // empty filtered
	} {
		u.Policy = tc.policy
		got, err := ExportAll(u, ns, []model.Inbound{in}, exts, relays, now)
		if err != nil || len(got) != tc.count {
			t.Fatal(tc, got, err)
		}
	}
	u.Policy = model.AccessPolicy{}
	exitIn := in
	exitIn.ID, exitIn.Name = 5, "second"
	relay.ExitType, relay.ExitExternalID, relay.ExitInboundID = "inbound", nil, &exitIn.ID
	in.ConfigJSON = `{"transport":"xhttp"}`
	eps, err = ExportAll(u, ns, []model.Inbound{in, exitIn}, nil, []model.Relay{relay}, now)
	if err != nil || len(eps) != 3 || eps[2].DialerProxy != eps[0].Name || eps[2].UUID != u.UUID {
		t.Fatal(eps, err)
	}
	// sing-box cannot render the XHTTP entry. A relay referencing it must also be omitted.
	if b, n, err := RenderWithCount("singbox", eps, ""); err != nil || n != 1 || strings.Contains(string(b), "detour") {
		t.Fatal(string(b), n, err)
	}
}
