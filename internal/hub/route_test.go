package hub_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/orbishub/orbishub/internal/model"
	p "github.com/orbishub/orbishub/internal/protocol"
)

// A real WS peer keeps DNS, routing and raw socket privileges out of the API tests.
func connectReplyingAgent(t *testing.T, f *fixture, n model.Node, supportsTrace bool, trace func(p.TraceRoutePayload) p.TraceRouteAckPayload) *atomic.Int64 {
	t.Helper()
	wsURL := "ws" + strings.TrimPrefix(f.url, "http") + "/ws/agent"
	c, _, err := websocket.DefaultDialer.Dial(wsURL, http.Header{"Authorization": {"Bearer " + n.Token}})
	if err != nil {
		t.Fatal(err)
	}
	hello, err := p.NewEnvelope(p.Hello, "", p.HelloPayload{AgentVersion: "route-test", SupportsTrace: supportsTrace})
	if err != nil || c.WriteJSON(hello) != nil {
		c.Close()
		t.Fatal("send Agent hello", err)
	}
	var calls atomic.Int64
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			var env p.Envelope
			if c.ReadJSON(&env) != nil {
				return
			}
			var kind string
			var ack any
			switch env.Type {
			case p.TraceRoute:
				var req p.TraceRoutePayload
				if err := json.Unmarshal(env.Payload, &req); err != nil || req.MaxHops != 30 {
					t.Errorf("invalid trace command: %s", env.Payload)
					return
				}
				calls.Add(1)
				kind, ack = p.TraceRouteAck, trace(req)
			case p.ProbeLatency:
				var req p.ProbeLatencyPayload
				if err := json.Unmarshal(env.Payload, &req); err != nil {
					t.Error(err)
					return
				}
				var points []model.LatencyPointResult
				for _, target := range req.Targets {
					points = append(points, model.LatencyPointResult{Name: target.Name, OK: true, LatencyMs: 10})
				}
				kind = p.ProbeLatencyAck
				ack = p.ProbeLatencyAckPayload{CommandAckPayload: p.CommandAckPayload{OK: true}, UpdatedAt: time.Now().Unix(), Points: points}
			default:
				t.Errorf("unexpected command %s", env.Type)
				return
			}
			reply, err := p.NewEnvelope(kind, env.RequestID, ack)
			if err != nil || c.WriteJSON(reply) != nil {
				return
			}
		}
	}()
	t.Cleanup(func() {
		c.Close()
		<-done
	})
	waitForLatency(t, "trace Agent hello", func() bool {
		node, err := f.store.GetNode(n.ID)
		return err == nil && node.AgentVersion == "route-test"
	})
	return &calls
}

func TestRouteLegacyAgent(t *testing.T) {
	f := setup(t)
	f.login("first-password", 200)
	var n model.Node
	f.request("POST", "/api/nodes", `{"name":"legacy"}`, 201, &n)
	f.request("PUT", "/api/settings", `{"latency_targets":[{"name":"a","host":"192.0.2.1","port":80,"enabled":true}]}`, 200, nil)
	calls := connectReplyingAgent(t, f, n, false, func(req p.TraceRoutePayload) p.TraceRouteAckPayload {
		t.Errorf("legacy Agent received trace: %+v", req)
		return p.TraceRouteAckPayload{}
	})
	waitForLatency(t, "route diagnostic at hello", func() bool {
		r, err := f.store.GetNodeRoute(n.ID)
		return err == nil && len(r.Points) == 1 && strings.Contains(r.Points[0].Error, "upgrade")
	})
	var r model.NodeRoute
	f.request("POST", fmt.Sprintf("/api/nodes/%d/route/probe", n.ID), "", 200, &r)
	if len(r.Points) != 1 || !strings.Contains(r.Points[0].Error, "upgrade") || calls.Load() != 0 {
		t.Fatalf("legacy probe = %+v; calls = %d", r, calls.Load())
	}
}

func TestClearTargetsDuringRouteProbe(t *testing.T) {
	f := setup(t)
	f.login("first-password", 200)
	var n model.Node
	f.request("POST", "/api/nodes", `{"name":"edge"}`, 201, &n)
	path := fmt.Sprintf("/api/nodes/%d", n.ID)
	started := make(chan struct{}, 1)
	resume := make(chan struct{})
	calls := connectReplyingAgent(t, f, n, true, func(req p.TraceRoutePayload) p.TraceRouteAckPayload {
		started <- struct{}{}
		<-resume
		return p.TraceRouteAckPayload{CommandAckPayload: p.CommandAckPayload{OK: true}, Host: req.Host,
			IP: req.Host, Family: "IPv4", Reached: true, Hops: []p.TraceRouteHop{{TTL: 1, IP: req.Host, RttMs: 5}}}
	})
	defer close(resume)
	f.request("PUT", "/api/settings", `{"latency_targets":[{"name":"changed","host":"59.43.1.2","port":443,"enabled":true}]}`, 200, nil)
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("global target edit did not start a trace")
	}
	f.request("PUT", path+"/latency-targets", `{"custom":true,"points":[]}`, 200, nil)
	resume <- struct{}{}
	// A manual request waits for the old trace to finish before returning.
	var probe model.NodeRoute
	f.request("POST", path+"/route/probe", "", 200, &probe)
	if probe.CheckedAt <= 0 || probe.Points == nil || len(probe.Points) != 0 || calls.Load() != 1 {
		t.Fatalf("after clearing: probe=%+v calls=%d", probe, calls.Load())
	}
	var saved model.NodeRoute
	f.request("GET", path+"/route", "", 200, &saved)
	if saved.CheckedAt != 0 || saved.Points == nil || len(saved.Points) != 0 {
		t.Fatalf("late acknowledgment restored the old route: %+v", saved)
	}
}

func TestRoutePerNodeConcurrency(t *testing.T) {
	f := setup(t)
	f.login("first-password", 200)
	var node model.Node
	f.request("POST", "/api/nodes", `{"name":"parallel"}`, 201, &node)
	// A literal has exactly one command per target. The hello starts the
	// first batch automatically, and a manual probe starts the second one.
	settings, err := f.store.GetAll()
	if err != nil {
		t.Fatal(err)
	}
	for i := range 5 {
		host := fmt.Sprintf("192.0.2.%d", i+1)
		settings.LatencyTargets = append(settings.LatencyTargets, model.LatencyTarget{Name: host, Host: host, Enabled: true, Port: 80})
	}
	if err := f.store.SetManyWithProbeChanges(settings, nil); err != nil {
		t.Fatal(err)
	}
	wsURL := "ws" + strings.TrimPrefix(f.url, "http") + "/ws/agent"
	c, _, err := websocket.DefaultDialer.Dial(wsURL, http.Header{"Authorization": {"Bearer " + node.Token}})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	hello, _ := p.NewEnvelope(p.Hello, "", p.HelloPayload{SupportsTrace: true, AgentVersion: "parallel"})
	if err := c.WriteJSON(hello); err != nil {
		t.Fatal(err)
	}
	commands := make(chan p.Envelope, 12)
	go func() {
		defer close(commands)
		for {
			var env p.Envelope
			if err := c.ReadJSON(&env); err != nil {
				return
			}
			if env.Type == p.TraceRoute {
				commands <- env
			}
		}
	}()
	result := make(chan error, 1)
	probe := func() {
		req, _ := http.NewRequestWithContext(t.Context(), "POST", fmt.Sprintf("%s/api/nodes/%d/route/probe", f.url, node.ID), nil)
		req.Header.Set("Authorization", "Bearer "+f.token)
		resp, err := f.client.Do(req)
		if err == nil {
			defer resp.Body.Close()
			if resp.StatusCode != 200 {
				body, _ := io.ReadAll(resp.Body)
				err = fmt.Errorf("status %d: %s", resp.StatusCode, body)
			}
		}
		result <- err
	}
	read := func() p.Envelope {
		t.Helper()
		select {
		case env := <-commands:
			if env.Type != p.TraceRoute {
				t.Fatalf("unexpected trace command: %s", env.Type)
			}
			return env
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for a trace command")
			return p.Envelope{}
		}
	}
	ack := func(env p.Envelope) {
		t.Helper()
		var req p.TraceRoutePayload
		if err := json.Unmarshal(env.Payload, &req); err != nil {
			t.Fatal(err)
		}
		reply, _ := p.NewEnvelope(p.TraceRouteAck, env.RequestID, p.TraceRouteAckPayload{
			CommandAckPayload: p.CommandAckPayload{OK: true}, Host: req.Host, IP: req.Host, Family: "IPv4",
		})
		if err := c.WriteJSON(reply); err != nil {
			t.Fatal(err)
		}
	}
	noCommand := func() {
		t.Helper()
		select {
		case env := <-commands:
			t.Fatalf("unexpected concurrent trace: %s", env.Payload)
		case <-time.After(75 * time.Millisecond):
		}
	}
	first := []p.Envelope{read(), read(), read(), read()}
	go probe()
	noCommand()
	ack(first[0])
	last := read()
	for _, env := range first[1:] {
		ack(env)
	}
	noCommand() // The second job must wait for the first job's final reply.
	ack(last)
	for range 5 {
		ack(read())
	}
	if err := <-result; err != nil {
		t.Fatal(err)
	}
}
