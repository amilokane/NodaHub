package singbox

import (
	"encoding/json"
	"github.com/orbishub/orbishub/internal/kernel/spec"
	"github.com/orbishub/orbishub/internal/model"
	"strings"
	"testing"
)

func TestProtocols(t *testing.T) {
	a := New()
	cert := int64(7)
	for _, proto := range strings.Fields("vless vmess trojan shadowsocks hysteria2 tuic anytls") {
		t.Run(proto, func(t *testing.T) {
			i := model.Inbound{ID: 1, Enabled: true, Port: 443, CertID: &cert, KernelType: "singbox", Protocol: proto, ConfigJSON: `{"default_uuid":"8e5d4b96-0162-4ce3-80dd-f7ebbbe8e523","ss_method":"aes-128-gcm","server_password":"credential"}`}
			ctx := spec.RenderContext{Inbounds: []model.Inbound{i}, Node: model.Node{Host: "example.org"}}
			if e := a.ValidateInbound(i); e != nil {
				t.Fatal(e)
			}
			raw, e := a.RenderServerConfig(ctx)
			if e != nil {
				t.Fatal(e)
			}
			var cfg struct{ Inbounds []map[string]any }
			if e = json.Unmarshal(raw, &cfg); e != nil || len(cfg.Inbounds) != 1 {
				t.Fatal(string(raw), e)
			}
			if cfg.Inbounds[0]["type"] != proto || !strings.Contains(string(raw), "in-1") {
				t.Fatal(string(raw))
			}
			ep, e := a.ExportEndpoints(ctx)
			if e != nil || len(ep) != 1 || ep[0].Host != "example.org" || ep[0].Port != 443 || ep[0].Protocol != proto {
				t.Fatal(ep, e)
			}
			i.ConfigJSON = `{"transport":"invalid"}`
			if a.ValidateInbound(i) == nil {
				t.Error("invalid transport accepted")
			}
		})
	}
}
func TestAuthorizedSS2022(t *testing.T) {
	i := model.Inbound{ID: 2, Enabled: true, Port: 443, KernelType: "singbox", Protocol: "shadowsocks", ConfigJSON: `{"ss_method":"2022-blake3-aes-128-gcm","server_password":"AAAAAAAAAAAAAAAAAAAAAA=="}`}
	ctx := spec.RenderContext{Inbounds: []model.Inbound{i}, Users: map[int64][]model.User{2: {{Username: "alice", Password: "AQEBAQEBAQEBAQEBAQEBAQ=="}}}}
	a := New()
	raw, e := a.RenderServerConfig(ctx)
	if e != nil || !strings.Contains(string(raw), "alice") {
		t.Fatal(string(raw), e)
	}
	ep, e := a.ExportEndpoints(ctx)
	if e != nil || len(ep) != 1 || ep[0].Password != "AAAAAAAAAAAAAAAAAAAAAA==:AQEBAQEBAQEBAQEBAQEBAQ==" {
		t.Fatal(ep, e)
	}
}
