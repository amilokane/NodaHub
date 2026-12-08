package hub_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/orbishub/orbishub/internal/model"
)

func TestMoveServerDetourBetweenEntryNodes(t *testing.T) {
	f := setup(t)
	f.login("first-password", 200)
	entry := func(kind string) (model.Inbound, *websocket.Conn) {
		t.Helper()
		n, err := f.store.CreateNode(model.Node{Name: kind, Host: kind + ".test", Enabled: true})
		if err != nil {
			t.Fatal(err)
		}
		in, err := f.store.CreateInbound(model.Inbound{NodeID: n.ID, Name: kind, KernelType: kind,
			Protocol: "vless", Port: 443, Enabled: true, ConfigJSON: "{}"})
		if err != nil {
			t.Fatal(err)
		}
		conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(f.url, "http")+"/ws/agent",
			http.Header{"Authorization": []string{"Bearer " + n.Token}})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.Close() })
		deadline := time.Now().Add(3 * time.Second)
		for {
			var live model.Node
			f.request("GET", fmt.Sprintf("/api/nodes/%d", n.ID), "", 200, &live)
			if live.Online {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("agent session not registered")
			}
			time.Sleep(5 * time.Millisecond)
		}
		return in, conn
	}
	xray, first := entry("xray")
	singbox, second := entry("singbox")
	var external model.ExternalNode
	f.request("POST", "/api/external-nodes", `{"raw_uri":"trojan://test@exit.test:443#external"}`, 201, &external)
	relayBody := fmt.Sprintf(`{"name":"detour","mode":"server_detour","entry_inbound_id":%d,"exit_type":"external","exit_external_id":%d}`, xray.ID, external.ID)
	var relay model.Relay
	f.request("POST", "/api/relays", relayBody, 201, &relay)
	check := func(conn *websocket.Conn, kind string, present bool) {
		t.Helper()
		gotKind, out := readRoutingPush(t, conn)
		tag := fmt.Sprintf("relay-%d", relay.ID)
		if gotKind != kind || (out[tag] != nil) != present {
			t.Fatalf("unexpected %s push: relay %s present = %t", gotKind, tag, out[tag] != nil)
		}
	}
	check(first, "xray", true)
	relayPath := fmt.Sprintf("/api/relays/%d", relay.ID)
	f.request("PUT", relayPath, fmt.Sprintf(`{"entry_inbound_id":%d}`, singbox.ID), 200, nil)
	check(first, "xray", false)
	check(second, "singbox", true)
	f.request("DELETE", relayPath, "", 200, nil)
	check(second, "singbox", false)
}
