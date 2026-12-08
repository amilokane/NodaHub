package sub

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/orbishub/orbishub/internal/kernel"
	"github.com/orbishub/orbishub/internal/model"
)

func TestHysteria2PortHoppingRenderAndParse(t *testing.T) {
	ep := Endpoint{
		ProxyEndpoint: kernel.ProxyEndpoint{
			Name:     "HK-Hy2",
			Protocol: "hysteria2",
			Host:     "hk.example.com",
			Port:     443,
			Password: "secret",
			Config: kernel.InboundConfig{
				Transport:      "udp",
				Security:       "tls",
				SNI:            "hk.example.com",
				Hy2HopPorts:    "20000-20999,30000-30499",
				Hy2HopInterval: 30,
			},
		},
		Source: "managed",
	}

	uri := ep.URI()
	if !strings.Contains(uri, "mport=20000-20999%2C30000-30499") {
		t.Fatalf("expected mport in URI, got %s", uri)
	}

	mih, _, err := RenderWithCount("mihomo", []Endpoint{ep}, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(mih), "ports: 20000-20999,30000-30499") || !strings.Contains(string(mih), "hop-interval: 30") {
		t.Fatalf("unexpected mihomo render:\n%s", mih)
	}

	sb, _, err := RenderWithCount("singbox", []Endpoint{ep}, "")
	if err != nil {
		t.Fatal(err)
	}
	var sbDoc map[string]any
	if err := json.Unmarshal(sb, &sbDoc); err != nil {
		t.Fatal(err)
	}
	outs := sbDoc["outbounds"].([]any)
	var hy2 map[string]any
	for _, raw := range outs {
		m := raw.(map[string]any)
		if m["type"] == "hysteria2" {
			hy2 = m
			break
		}
	}
	if hy2 == nil || hy2["server_port"] != nil || hy2["hop_interval"] != "30s" {
		t.Fatalf("unexpected sing-box hysteria2 outbound: %+v", hy2)
	}
	ports, _ := hy2["server_ports"].([]any)
	if len(ports) != 2 || ports[0] != "20000:20999" || ports[1] != "30000:30499" {
		t.Fatalf("unexpected sing-box server_ports: %+v", ports)
	}

	eg, _, err := RenderWithCount("egern", []Endpoint{ep}, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(eg), "ports: 20000-20999,30000-30499") {
		t.Fatalf("unexpected egern render:\n%s", eg)
	}

	for _, format := range []string{"surge", "loon"} {
		prof, _, err := RenderWithCount(format, []Endpoint{ep}, "")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(prof), `port-hopping="20000-20999,30000-30499"`) {
			t.Fatalf("unexpected %s render:\n%s", format, prof)
		}
	}

	// Round-trip parse URI & Clash YAML.
	parsed, problems := ParseExternalURIs(uri)
	if len(problems) != 0 || len(parsed) != 1 {
		t.Fatalf("parse URI failed: %+v %+v", parsed, problems)
	}
	var cfg model.ExternalNodeConfig
	_ = json.Unmarshal([]byte(parsed[0].ConfigJSON), &cfg)
	if cfg.Hy2HopPorts != "20000-20999,30000-30499" {
		t.Fatalf("expected round-tripped mport, got %+v", cfg)
	}
}
