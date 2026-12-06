package sub

import "testing"

func TestParseExternalImportClashYAML(t *testing.T) {
	clash := `
proxies:
  - name: "HK-VLESS"
    type: vless
    server: hk.example.com
    port: 443
    uuid: 11111111-2222-3333-4444-555555555555
    tls: true
    servername: www.microsoft.com
    client-fingerprint: chrome
    flow: xtls-rprx-vision
    reality-opts:
      public-key: abcdef123456
      short-id: 01ab
  - name: "JP-SS"
    type: ss
    server: jp.example.com
    port: 8388
    cipher: aes-256-gcm
    password: secret-password
  - name: "US-HY2"
    type: hysteria2
    server: us.example.com
    port: 8443
    password: hy2-password
    sni: us.example.com
    up: 100 Mbps
    down: 500 Mbps
    skip-cert-verify: true
  - name: "SG-Trojan-WS"
    type: trojan
    server: sg.example.com
    port: 443
    password: tr-password
    sni: sg.example.com
    network: ws
    ws-opts:
      path: /ws
      headers:
        Host: cdn.example.com
  - name: "Unsupported"
    type: ssr
    server: bad.example.com
    port: 443
`
	nodes, errs := ParseExternalImport(clash)
	if len(nodes) != 4 {
		t.Fatalf("expected 4 valid nodes, got %d (errs=%v)", len(nodes), errs)
	}
	if len(errs) != 1 {
		t.Fatalf("expected 1 error for unsupported protocol, got %v", errs)
	}
	if nodes[0].Protocol != "vless" || nodes[1].Protocol != "shadowsocks" || nodes[2].Protocol != "hysteria2" || nodes[3].Protocol != "trojan" {
		t.Fatalf("unexpected protocols: %+v", nodes)
	}
	for _, n := range nodes {
		if _, err := ExternalNodeToEndpoint(n); err != nil {
			t.Fatalf("node %s failed ExternalNodeToEndpoint: %v", n.Name, err)
		}
	}
}
