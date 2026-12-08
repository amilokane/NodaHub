package agent

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/orbishub/orbishub/internal/config"
	p "github.com/orbishub/orbishub/internal/protocol"
)

func TestAgentPingNotBlockedByLongCommand(t *testing.T) {
	serverConn := make(chan *websocket.Conn, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		up := websocket.Upgrader{}
		if conn, err := up.Upgrade(w, r, nil); err == nil {
			serverConn <- conn
		}
	}))
	defer srv.Close()

	started := make(chan struct{})
	release := make(chan struct{})
	client := Client{
		Config: config.AgentConfig{HeartbeatInterval: time.Hour},
		Handler: func(ctx context.Context, env p.Envelope) (p.Envelope, error) {
			if env.Type == p.InstallKernel {
				close(started)
				select {
				case <-release:
				case <-ctx.Done():
					return p.Envelope{}, ctx.Err()
				}
				return p.NewEnvelope(p.CommandAck, env.RequestID, p.CommandAckPayload{OK: true})
			}
			return p.NewEnvelope(p.CommandAck, env.RequestID, p.CommandAckPayload{OK: true})
		},
	}

	agentConn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		client.session(t.Context(), agentConn, time.Now(), nil)
	}()
	hub := <-serverConn
	defer func() { close(release); hub.Close(); <-done }()

	hub.SetReadDeadline(time.Now().Add(5 * time.Second))
	var hello p.Envelope
	if err := hub.ReadJSON(&hello); err != nil || hello.Type != p.Hello {
		t.Fatalf("expected hello, got %+v (%v)", hello, err)
	}

	// Start a blocking command and verify a subsequent Ping still gets an immediate Pong.
	installEnv, _ := p.NewEnvelope(p.InstallKernel, "req-install", p.InstallKernelPayload{KernelType: "singbox"})
	if err := hub.WriteJSON(installEnv); err != nil {
		t.Fatal(err)
	}
	<-started

	pingEnv, _ := p.NewEnvelope(p.Ping, "req-ping", p.PingPayload{})
	if err := hub.WriteJSON(pingEnv); err != nil {
		t.Fatal(err)
	}
	var pong p.Envelope
	if err := hub.ReadJSON(&pong); err != nil || pong.Type != p.Pong || pong.RequestID != "req-ping" {
		t.Fatalf("expected immediate pong during slow command, got %+v (%v)", pong, err)
	}
}
