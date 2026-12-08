package sub

import (
	"encoding/base64"
	"encoding/json"
	"github.com/orbishub/orbishub/internal/model"
	"gopkg.in/yaml.v3"
	"strings"
	"testing"
	"time"
)

func TestMixedSubscription(t *testing.T) {
	// RFC 7748 section 6.1, Alice's X25519 key pair.
	const private = "dwdtCnMYpX08FsFyUbJmRd9ML4frwJkqsXf7pR25LCo"
	const public = "hSDwCYkwp1R0i33ctD73Wg2_Og0mOBr066SpjqqbTmo"
	now := time.Now()
	past := now.Add(-time.Minute)
	ns := []model.Node{{ID: 1, Enabled: true, Host: "2001:db8::1"}, {ID: 2, Enabled: true, Host: "example.com"}, {ID: 3}, {ID: 4, Enabled: true, ExpireAt: &past}, {ID: 5, Enabled: true, TrafficLimit: 10, TrafficUsed: 10}}
	ins := []model.Inbound{}
	cert := int64(1)
	for j, p := range []string{"vless", "vmess", "trojan", "shadowsocks", "hysteria2", "tuic", "anytls"} {
		kind := "singbox"
		if j < 3 {
			kind = "xray"
		}
		cfg := []string{`{"transport":"grpc","security":"reality","grpc_service_name":"rpc","reality_dest":"e.io:443","reality_server_names":["e.io"],"reality_private_key":"` + private + `","reality_short_ids":["00"]}`, `{"transport":"ws","ws_path":"/socket"}`, `{}`, `{"ss_method":"aes-128-gcm","server_password":"secret"}`, `{"hy2_obfs_pass":"obfs","hy2_up_mbps":100,"hy2_down_mbps":200}`, `{}`, `{}`}[j]
		ins = append(ins, model.Inbound{ID: int64(j + 1), NodeID: int64(1 + j%2), KernelType: kind, Enabled: true, Protocol: p, ConfigJSON: cfg, CertID: &cert, Port: 443, Name: "PROXY"})
	}
	x := ins[0]
	x.ID, x.Name, x.ConfigJSON = 8, "xhttp-only", `{"transport":"xhttp"}`
	ins = append(ins, x)
	for id := int64(3); id <= 5; id++ {
		i := ins[0]
		i.NodeID = id
		ins = append(ins, i)
	}
	eps, e := ExportAll(model.User{Enabled: true, Password: "p@ss", UUID: "id"}, ns, ins, nil, nil, now)
	if e != nil || len(eps) != 8 {
		t.Fatal(e, len(eps))
	}
	render := func(f, tmpl string) []byte {
		b, _, e := RenderWithCount(f, eps, tmpl)
		if e != nil || strings.Contains(string(b), private) {
			t.Fatal(f, e)
		}
		return b
	}
	var m struct {
		Port    int `yaml:"mixed-port"`
		Proxies []obj
		Groups  []obj `yaml:"proxy-groups"`
	}
	if e = yaml.Unmarshal(render("mihomo", "mixed-port: 1234\nproxies: []\nproxy-groups: [{name: Custom, type: select, proxies: [PROXY]}]"), &m); e != nil || m.Port != 1234 || len(m.Proxies) != 8 || m.Proxies[7]["network"] != "xhttp" || m.Proxies[4]["up"] != "100 Mbps" || m.Proxies[4]["down"] != "200 Mbps" || len(m.Groups) != 3 || m.Proxies[0]["network"] != "grpc" {
		t.Fatal(m, e)
	}
	var s struct {
		Log       obj
		Outbounds []obj
	}
	sb := render("singbox", `{"log":{"level":"warn"},"outbounds":[{"tag":"bypass","type":"direct"}]}`)
	if strings.Contains(string(sb), "xhttp") {
		t.Fatal("xhttp leaked into sing-box config")
	}
	if e = json.Unmarshal(sb, &s); e != nil || s.Log["level"] != "warn" || len(s.Outbounds) != 11 || s.Outbounds[2]["tls"].(obj)["reality"].(obj)["public_key"] != public {
		t.Fatal(s, e)
	}
	uri := string(render("uri", ""))
	lines := strings.Split(uri, "\n")
	for j, p := range strings.Fields("vless vmess trojan ss hysteria2 tuic anytls") {
		if !strings.HasPrefix(lines[j], p+"://") {
			t.Fatal(lines[j])
		}
	}
	if len(lines) != 8 || !strings.Contains(lines[7], "type=xhttp") {
		t.Fatal(uri)
	}
	if !strings.Contains(lines[0], "pbk="+public) || !strings.Contains(lines[0], "serviceName=rpc") || !strings.Contains(lines[0], "[2001:db8::1]:443") {
		t.Fatal(lines[0])
	}
	b, e := base64.StdEncoding.DecodeString(string(render("base64", "")))
	if e != nil || string(b) != uri {
		t.Fatal(e)
	}
}
func TestDetectFormat(t *testing.T) {
	for ua, w := range map[string]string{
		"Clash.Meta": "mihomo", "mihomo/1.2": "mihomo", "Stash": "mihomo",
		"FlClash": "mihomo", "clash-verge": "mihomo", "ClashMeta": "mihomo",
		"sing-box": "singbox", "SFA/1.8": "singbox", "SFI": "singbox", "SFM": "singbox",
		"Hiddify": "singbox", "Karing": "singbox", "Shadowrocket": "base64", "v2rayN": "base64",
		"Bettbox/1.0": "mihomo", "Verge/2.0": "mihomo", "NekoBox/1.4": "singbox",
		"Egern/2.12 CFNetwork": "egern", "Surge iOS/5 CFNetwork": "surge", "Loon/3.5": "loon",
		"V2Box/1.0": "base64", "v2rayNG/1.9": "base64", "not-sfa2": "base64", "word_sfi": "base64",
	} {
		if DetectFormat(ua, "") != w || DetectFormat(ua, "uri") != "uri" {
			t.Fatal(ua)
		}
	}
	for _, format := range strings.Fields("mihomo egern surge loon singbox base64 uri") {
		if got := DetectFormat("Clash", strings.ToUpper(format)); got != format {
			t.Errorf("explicit %s returned %s", format, got)
		}
	}
}
