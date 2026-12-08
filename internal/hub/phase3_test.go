package hub_test

import (
	"encoding/json"
	"fmt"
	"github.com/gorilla/websocket"
	"github.com/orbishub/orbishub/internal/model"
	p "github.com/orbishub/orbishub/internal/protocol"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestPhase3DistributionAndAccounting(t *testing.T) {
	f := setup(t)
	f.login("first-password", 200)
	var n model.Node
	f.request("POST", "/api/nodes", `{"name":"edge","traffic_multiplier":2}`, 201, &n)
	var cert model.Certificate
	raw := f.request("POST", "/api/certificates", `{"name":"cert","domain":"edge.example","provider":"self_signed","dns_config":{"secret":"hidden"}}`, 201, &cert)
	for _, v := range []string{"key_pem", "cert_pem", "dns_config", "hidden"} {
		if strings.Contains(raw, v) {
			t.Fatal("secret field returned", v)
		}
	}
	path := fmt.Sprintf("/api/certificates/%d", cert.ID)
	f.request("PUT", path, `{"name":"updated"}`, 200, nil)
	var in model.Inbound
	f.request("POST", fmt.Sprintf("/api/nodes/%d/inbounds", n.ID), fmt.Sprintf(`{"kernel_type":"singbox","name":"tuic","protocol":"tuic","port":443,"cert_id":%d}`, cert.ID), 201, &in)
	f.request("DELETE", path, "", 409, nil)
	var cs []model.Certificate
	f.request("GET", "/api/certificates", "", 200, &cs)
	if len(cs) != 1 || cs[0].InUseCount != 1 {
		t.Fatal(cs)
	}
	_, e := f.store.DB.Exec(`INSERT INTO users(username,uuid,password,sub_token,traffic_limit,created_at,updated_at) VALUES('alice','uuid','pw','token',20,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`)
	if e != nil {
		t.Fatal(e)
	}
	ws, _, e := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(f.url, "http")+"/ws/agent", http.Header{"Authorization": []string{"Bearer " + n.Token}})
	if e != nil {
		t.Fatal(e)
	}
	defer ws.Close()
	read := func() p.Envelope {
		t.Helper()
		ws.SetReadDeadline(time.Now().Add(3 * time.Second))
		var env p.Envelope
		if e := ws.ReadJSON(&env); e != nil {
			t.Fatal(e)
		}
		return env
	}
	ack := func(env p.Envelope, kind string, data any) {
		t.Helper()
		a, e := p.NewEnvelope(kind, env.RequestID, data)
		if e != nil {
			t.Fatal(e)
		}
		if e = ws.WriteJSON(a); e != nil {
			t.Fatal(e)
		}
	}
	push := func() p.PushKernelConfigPayload {
		t.Helper()
		env := read()
		var cfg p.PushKernelConfigPayload
		if env.Type != p.PushKernelConfig || json.Unmarshal(env.Payload, &cfg) != nil {
			t.Fatal(env.Type)
		}
		ack(env, p.ConfigAck, p.ConfigAckPayload{CommandAckPayload: p.CommandAckPayload{OK: true}, ConfigHash: cfg.ConfigHash})
		return cfg
	}
	old, _ := f.store.GetCertificate(cert.ID)
	f.request("POST", path+"/renew", "", 200, nil)
	cfg := push()
	if len(cfg.Certificates) != 1 || cfg.Certificates[0].CertPEM == old.CertPEM {
		t.Fatal("renewed material not distributed")
	}
	tag := fmt.Sprintf("in-%d", in.ID)
	wantID := cfg.StatsUserIDs[tag]["alice"]
	if wantID == 0 {
		t.Fatal("push omitted the account ID for this inbound")
	}
	env, _ := p.NewEnvelope(p.TrafficReport, "", map[string]any{"entries": []p.TrafficReportPayload{{UserIdentifier: "alice", InboundTag: fmt.Sprintf("in-%d", in.ID), Upload: 6, Download: 4}, {Upload: 2}}})
	if e = ws.WriteJSON(env); e != nil {
		t.Fatal(e)
	}
	kick := read()
	var k p.KickUserPayload
	if kick.Type != p.KickUser || json.Unmarshal(kick.Payload, &k) != nil || len(k.Identifiers) != 1 || k.Identifiers[0] != "alice" || len(k.UserIDs) != 1 || k.UserIDs[0] != wantID {
		t.Fatal(kick.Type, k)
	}
	ack(kick, p.CommandAck, p.CommandAckPayload{OK: true})
	cfg = push()
	if strings.Contains(string(cfg.Config), "alice") {
		t.Fatal("over-quota user retained")
	}
	var summary struct {
		Upload   int64 `json:"total_upload"`
		Download int64 `json:"total_download"`
		Series   []struct{ Hour, Upload, Download int64 }
		Users    []struct {
			Username         string
			Upload, Download int64
		} `json:"by_user"`
	}
	f.request("GET", "/api/traffic/summary?range=24h", "", 200, &summary)
	if summary.Upload != 16 || summary.Download != 8 || len(summary.Series) != 1 || len(summary.Users) != 1 || summary.Users[0].Upload != 12 {
		t.Fatal(summary)
	}
	n, e = f.store.GetNode(n.ID)
	if e != nil || n.TrafficUsed != 24 {
		t.Fatal(n.TrafficUsed, e)
	}
	f.request("DELETE", path+"?force=1", "", 200, nil)
	cfg = push()
	if len(cfg.Certificates) != 0 {
		t.Fatal("deleted certificate distributed")
	}
}
