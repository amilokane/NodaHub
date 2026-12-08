package hub_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/orbishub/orbishub/internal/model"
	p "github.com/orbishub/orbishub/internal/protocol"
)

func TestRestoreStopsRetiredAgentSessions(t *testing.T) {
	for _, tc := range []struct {
		name        string
		online      bool
		replace     bool
		legacy      bool
		beforeHello bool
	}{
		{name: "online removed", online: true},
		{name: "online before hello", online: true, beforeHello: true},
		{name: "online rotated legacy", online: true, replace: true, legacy: true},
		{name: "offline removed legacy", legacy: true},
		{name: "offline rotated", replace: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := setup(t)
			f.login("first-password", 200)
			ctx := context.Background()
			backup, err := f.store.ExportBackup(ctx)
			if err != nil {
				t.Fatal(err)
			}
			node, err := f.store.CreateNode(model.Node{Name: "edge", Enabled: true, TrafficMultiplier: 1})
			if err != nil {
				t.Fatal(err)
			}
			if tc.replace {
				backup, err = f.store.ExportBackup(ctx)
				if err != nil {
					t.Fatal(err)
				}
				backup.Data.Nodes[0]["token"] = "restored-identity"
			}
			raw, err := json.Marshal(backup)
			if err != nil {
				t.Fatal(err)
			}
			url := "ws" + strings.TrimPrefix(f.url, "http") + "/ws/agent"
			headers := http.Header{"Authorization": {"Bearer " + node.Token}}
			dial := func() *websocket.Conn {
				t.Helper()
				c, _, err := websocket.DefaultDialer.Dial(url, headers)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { c.Close() })
				return c
			}
			send := func(c *websocket.Conn, kind, id string, payload any) {
				t.Helper()
				env, err := p.NewEnvelope(kind, id, payload)
				if err != nil {
					t.Fatal(err)
				}
				if err := c.WriteJSON(env); err != nil {
					t.Fatal(err)
				}
			}
			hello := p.HelloPayload{AgentVersion: "retired", SupportsStop: !tc.legacy,
				Kernels: map[string]p.KernelRuntimeInfo{"xray": {Installed: true, Running: true}}}
			var c *websocket.Conn
			if tc.online {
				c = dial()
				if !tc.beforeHello {
					send(c, p.Hello, "", hello)
				}
				deadline := time.Now().Add(3 * time.Second)
				for {
					var live model.Node
					f.request("GET", fmt.Sprintf("/api/nodes/%d", node.ID), "", 200, &live)
					if live.Online && (tc.beforeHello || live.LastSeenAt != nil) {
						break
					}
					if time.Now().After(deadline) {
						t.Fatal("pre-restore Hello was not processed")
					}
					time.Sleep(time.Millisecond)
				}
			} else if err := f.store.UpdateLastSeenAndMeta(node.ID, "linux", "", "retired"); err != nil {
				t.Fatal(err)
			}
			f.request("POST", "/api/backup/restore", string(raw), 200, nil)
			if !tc.online {
				c = dial()
			}
			if !tc.online || tc.beforeHello {
				send(c, p.Hello, "", hello)
			}
			checkStop := func(c *websocket.Conn) (p.Envelope, string) {
				t.Helper()
				c.SetReadDeadline(time.Now().Add(3 * time.Second))
				var cmd p.Envelope
				if err := c.ReadJSON(&cmd); err != nil {
					t.Fatal("missing stop command", err)
				}
				if cmd.RequestID == "" {
					t.Fatal("missing stop request ID")
				}
				if !tc.legacy {
					if cmd.Type != p.StopNode {
						t.Fatalf("received %s in stop-only session", cmd.Type)
					}
					return cmd, ""
				}
				var cfg p.PushKernelConfigPayload
				if cmd.Type != p.PushKernelConfig || json.Unmarshal(cmd.Payload, &cfg) != nil || cfg.KernelType != "xray" || cfg.ConfigHash == "" {
					t.Fatal("missing legacy shutdown configuration")
				}
				var kernel struct{ Inbounds []json.RawMessage }
				if json.Unmarshal(cfg.Config, &kernel) != nil || len(kernel.Inbounds) != 0 || len(cfg.Certificates) != 0 {
					t.Fatal("unsafe legacy shutdown configuration")
				}
				return cmd, cfg.ConfigHash
			}
			closed := func(c *websocket.Conn) {
				t.Helper()
				c.SetReadDeadline(time.Now().Add(3 * time.Second))
				_, _, err := c.ReadMessage()
				var timeout net.Error
				if err == nil || errors.As(err, &timeout) && timeout.Timeout() {
					t.Fatalf("expected peer to close, got %v", err)
				}
			}
			cmd, hash := checkStop(c)
			if tc.replace {
				send(c, p.Heartbeat, "", p.HeartbeatPayload{CPUPercent: 42, Kernels: hello.Kernels})
				send(c, p.TrafficReport, "", p.TrafficReportPayload{Upload: 123})
				send(c, p.TrafficBatch, "retired", p.TrafficBatchPayload{Stream: uuid.NewString(), Sequence: 1, Entries: []p.TrafficReportPayload{{Download: 456}}})
				// A negative or mismatched acknowledgement must keep the
				// obligation for a fresh stop-only session.
				if tc.legacy {
					send(c, p.ConfigAck, cmd.RequestID, p.ConfigAckPayload{CommandAckPayload: p.CommandAckPayload{OK: true}, ConfigHash: "unexpected"})
				} else {
					send(c, p.CommandAck, cmd.RequestID, p.CommandAckPayload{})
				}
				closed(c)
				if pending, err := f.store.IsPendingStopToken(node.Token); err != nil || !pending {
					t.Fatal("lost unconfirmed shutdown", err)
				}
				var restored model.Node
				f.request("GET", fmt.Sprintf("/api/nodes/%d", node.ID), "", 200, &restored)
				if restored.Online || restored.LastSeenAt != nil || restored.AgentVersion != "" || len(restored.Kernels) != 0 || restored.TrafficUsed != 0 || restored.CPUPercent != 0 {
					t.Fatal("retired Agent changed restored node")
				}
				c = dial()
				send(c, p.Hello, "", hello)
				cmd, hash = checkStop(c)
			}
			if tc.legacy {
				send(c, p.ConfigAck, cmd.RequestID, p.ConfigAckPayload{CommandAckPayload: p.CommandAckPayload{OK: true}, ConfigHash: hash})
			} else {
				send(c, p.CommandAck, cmd.RequestID, p.CommandAckPayload{OK: true})
			}
			closed(c)
			if pending, err := f.store.IsPendingStopToken(node.Token); err != nil || pending {
				t.Fatal("acknowledged shutdown still pending", err)
			}
			denied, resp, err := websocket.DefaultDialer.Dial(url, headers)
			if denied != nil {
				denied.Close()
			}
			if resp != nil {
				resp.Body.Close()
			}
			if err == nil || resp == nil || resp.StatusCode != http.StatusUnauthorized {
				t.Fatal("retired token still accepted after confirmation")
			}
		})
	}
}
