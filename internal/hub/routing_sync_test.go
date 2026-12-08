package hub_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/orbishub/orbishub/internal/model"
	p "github.com/orbishub/orbishub/internal/protocol"
)

// Read and acknowledge the actual push sent over the Agent WebSocket. The
// returned map contains the outbounds from that exact configuration generation.
func readRoutingPush(t *testing.T, ws *websocket.Conn) (string, map[string]map[string]any) {
	t.Helper()
	if err := ws.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	var env p.Envelope
	if err := ws.ReadJSON(&env); err != nil {
		t.Fatal(err)
	}
	if env.Type != p.PushKernelConfig {
		t.Fatalf("unexpected command %s", env.Type)
	}
	var push p.PushKernelConfigPayload
	if err := json.Unmarshal(env.Payload, &push); err != nil {
		t.Fatal(err)
	}
	var cfg struct{ Outbounds []map[string]any }
	if err := json.Unmarshal(push.Config, &cfg); err != nil {
		t.Fatal(err)
	}
	ack, err := p.NewEnvelope(p.ConfigAck, env.RequestID, p.ConfigAckPayload{CommandAckPayload: p.CommandAckPayload{OK: true}, ConfigHash: push.ConfigHash})
	if err != nil {
		t.Fatal(err)
	}
	if err = ws.WriteJSON(ack); err != nil {
		t.Fatal(err)
	}
	out := make(map[string]map[string]any)
	for _, v := range cfg.Outbounds {
		out[v["tag"].(string)] = v
	}
	return push.KernelType, out
}

func TestRoutingAndDetourPushes(t *testing.T) {
	f := setup(t)
	f.login("first-password", 200)
	var n model.Node
	f.request("POST", "/api/nodes", `{"name":"online"}`, 201, &n)
	nodePath := fmt.Sprintf("/api/nodes/%d", n.ID)
	// Exercise both reasons to push: an installed idle kernel and an active inbound.
	if err := f.store.UpsertKernel(n.ID, model.NodeKernel{KernelType: "xray", Installed: true}); err != nil {
		t.Fatal(err)
	}
	in, err := f.store.CreateInbound(model.Inbound{NodeID: n.ID, Name: "entry", KernelType: "singbox", Protocol: "vless", Enabled: true, Port: 443, ConfigJSON: "{}"})
	if err != nil {
		t.Fatal(err)
	}
	ws, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(f.url, "http")+"/ws/agent", http.Header{"Authorization": []string{"Bearer " + n.Token}})
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	// A heartbeat establishes that the upgraded connection has been registered.
	beat, err := p.NewEnvelope(p.Heartbeat, "", p.HeartbeatPayload{CPUPercent: 37})
	if err != nil {
		t.Fatal(err)
	}
	if err = ws.WriteJSON(beat); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		f.request("GET", nodePath, "", 200, &n)
		if n.CPUPercent == 37 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("heartbeat not received")
		}
		time.Sleep(5 * time.Millisecond)
	}
	f.request("PUT", nodePath+"/routing", `{"unlock":{"enabled":true,"type":"http","mode":"all","server":"proxy.test","port":8080}}`, 200, &n)
	if !n.Online || n.CPUPercent != 37 || n.Routing == nil || n.Routing.Unlock.Server != "proxy.test" {
		t.Fatal("routing response lost stored or online state")
	}
	gotKinds := map[string]bool{}
	for range 2 {
		kind, out := readRoutingPush(t, ws)
		gotKinds[kind] = true
		if out["unlock"] == nil {
			t.Fatalf("missing unlock in %s push", kind)
		}
	}
	if !gotKinds["singbox"] || !gotKinds["xray"] {
		t.Fatal(gotKinds)
	}
	var ext model.ExternalNode
	f.request("POST", "/api/external-nodes", `{"raw_uri":"trojan://pw@host.test:443#exit"}`, 201, &ext)
	var relay model.Relay
	post := fmt.Sprintf(`{"name":"relay","mode":"server_detour","entry_inbound_id":%d,"exit_type":"external","exit_external_id":%d}`, in.ID, ext.ID)
	f.request("POST", "/api/relays", post, 201, &relay)
	tag := fmt.Sprintf("relay-%d", relay.ID)
	check := func(host string) {
		t.Helper()
		kind, out := readRoutingPush(t, ws)
		if kind != "singbox" || out["unlock"] == nil {
			t.Fatalf("unexpected %s push", kind)
		}
		if host == "" {
			if _, ok := out[tag]; ok {
				t.Fatal("deleted detour remained in push")
			}
		} else if out[tag]["server"] != host {
			t.Fatalf("expected %s, got %v", host, out[tag])
		}
	}
	check("host.test")
	extPath := fmt.Sprintf("/api/external-nodes/%d", ext.ID)
	f.request("PUT", extPath, `{"host":"new.test"}`, 200, nil)
	check("new.test")
	f.request("PUT", extPath, `{"enabled":false}`, 200, nil)
	check("")
	f.request("PUT", extPath, `{"enabled":true}`, 200, nil)
	check("new.test")
	f.request("DELETE", extPath, "", 200, nil)
	check("")
}
