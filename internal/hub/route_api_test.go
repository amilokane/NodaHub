package hub_test

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/orbishub/orbishub/internal/config"
	"github.com/orbishub/orbishub/internal/hub"
	"github.com/orbishub/orbishub/internal/model"
	p "github.com/orbishub/orbishub/internal/protocol"
)

func TestRouteAPIAndTargetUpdates(t *testing.T) {
	f := setup(t)
	f.request("GET", "/api/nodes/1/route", "", 401, nil)
	f.request("POST", "/api/nodes/1/route/probe", "", 401, nil)
	f.login("first-password", 200)
	f.request("GET", "/api/nodes/1/route", "", 404, nil)
	f.request("POST", "/api/nodes/1/route/probe", "", 404, nil)
	var node model.Node
	f.request("POST", "/api/nodes", `{"name":"edge"}`, 201, &node)
	path := fmt.Sprintf("/api/nodes/%d", node.ID)
	getRoute := func() model.NodeRoute {
		t.Helper()
		var r model.NodeRoute
		f.request("GET", path+"/route", "", 200, &r)
		return r
	}
	if r := getRoute(); r.CheckedAt != 0 || r.Points == nil || len(r.Points) != 0 {
		t.Fatalf("missing route returned %+v", r)
	}
	f.request("POST", path+"/route/probe", "", 502, nil)
	// IPv4 uses a known prefix. IPv6 uses a unique-local hop, which needs
	// no external ASN resolver.
	calls := connectReplyingAgent(t, f, node, true, func(req p.TraceRoutePayload) p.TraceRouteAckPayload {
		reply := p.TraceRouteAckPayload{CommandAckPayload: p.CommandAckPayload{OK: true},
			Host: req.Host, IP: "59.43.1.8", Family: "IPv4", Reached: true}
		switch req.Family {
		case 0:
			if req.Host == "v4.example" {
				reply.IP = "219.158.1.8"
			}
		case 6:
			reply.Family, reply.IP = "IPv6", "fd00::8"
			if req.Host == "v4.example" {
				reply.OK, reply.Error, reply.Reached = false, p.TraceNoIPv6Address, false
			}
		default:
			t.Errorf("unexpected requested address family %d", req.Family)
		}
		if reply.OK {
			reply.Hops = []p.TraceRouteHop{{TTL: 1, IP: reply.IP, RttMs: 3.25}}
		}
		return reply
	})
	var empty model.NodeRoute
	f.request("POST", path+"/route/probe", "", 200, &empty)
	if empty.CheckedAt <= 0 || empty.Points == nil || len(empty.Points) != 0 || calls.Load() != 0 {
		t.Fatalf("empty probe = %+v, calls = %d", empty, calls.Load())
	}
	f.request("PUT", "/api/settings", `{"latency_targets":[
		{"name":"primary","host":"dual.example","port":443,"enabled":true},
		{"name":"optional","host":"v4.example","port":443,"enabled":false}]}`, 200, nil)
	waitForLatency(t, "global target change to probe routes and latency", func() bool {
		var current model.Node
		f.request("GET", path, "", 200, &current)
		return current.Latency != nil && len(current.Latency.Points) == 1 &&
			current.Latency.Points[0].Route == "电信 CN2 GIA"
	})
	var manual model.NodeRoute
	f.request("POST", path+"/route/probe", "", 200, &manual)
	if manual.CheckedAt <= 0 || len(manual.Points) != 1 || calls.Load() != 4 {
		t.Fatalf("trace = %+v, calls = %d", manual, calls.Load())
	}
	main := manual.Points[0]
	if main.Name != "primary" || main.Route != "电信 CN2 GIA" || !main.Reached || main.Family != "IPv4" ||
		len(main.Hops) != 1 || main.Hops[0].Net != "CN2" || main.Hops[0].RttMs != 3.25 ||
		main.IPv6 == nil || main.IPv6.Family != "IPv6" || !main.IPv6.Reached || len(main.IPv6.Hops) != 1 {
		t.Fatalf("dual-stack route = %+v, IPv6 = %+v", main, main.IPv6)
	}
	if saved := getRoute(); !reflect.DeepEqual(saved, manual) {
		t.Fatalf("saved = %+v, manual = %+v", saved, manual)
	}
	var measured model.NodeLatency
	f.request("POST", path+"/probe", "", 200, &measured)
	var nodes []model.Node
	f.request("GET", "/api/nodes", "", 200, &nodes)
	if len(measured.Points) != 1 || measured.Points[0].Route != main.Route || measured.Points[0].RouteV6 != main.IPv6.Route ||
		len(nodes) != 1 || !reflect.DeepEqual(nodes[0].Latency, &measured) {
		t.Fatalf("route labels on latency: %+v, nodes: %+v", measured.Points, nodes)
	}
	var dashboard model.DashboardSummary
	f.request("GET", "/api/dashboard", "", 200, &dashboard)
	if len(dashboard.Nodes) != 1 || !reflect.DeepEqual(nodes[0].Route, &manual) ||
		!reflect.DeepEqual(dashboard.Nodes[0].Route, nodes[0].Route) || !reflect.DeepEqual(dashboard.Nodes[0].Latency, nodes[0].Latency) {
		t.Fatal("node list and dashboard must expose the same latest route and latency")
	}
	restarted := httptest.NewServer(hub.NewServer(config.HubConfig{JWTSecret: "test-key"}, f.store, nil))
	defer restarted.Close()
	afterRestart := fixture{t: t, url: restarted.URL, client: restarted.Client(), token: f.token}
	var restored model.Node
	afterRestart.request("GET", path, "", 200, &restored)
	if restored.Online || !reflect.DeepEqual(restored.Latency, &measured) {
		t.Fatalf("persisted labels after restart = %+v", restored.Latency)
	}
	f.request("PUT", "/api/settings", `{"latency_targets":[
		{"name":"primary","host":"v4.example","port":443,"enabled":true},
		{"name":"optional","host":"v4.example","port":443,"enabled":false}]}`, 200, nil)
	waitForLatency(t, "same-name target with a new address", func() bool {
		r := getRoute()
		return len(r.Points) == 1 && r.Points[0].Name == "primary" && r.Points[0].Route == "联通 4837" && r.Points[0].IPv6 == nil
	})
	f.request("PUT", path+"/latency-targets", `{"custom":true,"points":["optional"]}`, 200, nil)
	waitForLatency(t, "custom target to trigger a new trace", func() bool {
		r := getRoute()
		return len(r.Points) == 1 && r.Points[0].Name == "optional" &&
			r.Points[0].Route == "联通 4837" && r.Points[0].IPv6 == nil && r.Points[0].Error == ""
	})
	f.request("PUT", "/api/settings", `{"latency_targets":[]}`, 200, nil)
	if r := getRoute(); r.CheckedAt != 0 || r.Points == nil || len(r.Points) != 0 {
		t.Fatalf("clearing global targets left %+v", r)
	}
	if _, err := f.store.GetNodeRoute(node.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("clearing global targets left stored route: %v", err)
	}
}

func TestRouteLegacySilentAcknowledgment(t *testing.T) {
	f := setup(t)
	f.login("first-password", 200)
	var node model.Node
	f.request("POST", "/api/nodes", `{"name":"trace"}`, 201, &node)
	f.request("PUT", "/api/settings", `{"latency_targets":[
		{"name":"empty","host":"192.0.2.1","port":80,"enabled":true},
		{"name":"timeouts","host":"192.0.2.2","port":80,"enabled":true},
		{"name":"partial","host":"192.0.2.3","port":80,"enabled":true}]}`, 200, nil)
	connectReplyingAgent(t, f, node, true, func(req p.TraceRoutePayload) p.TraceRouteAckPayload {
		ack := p.TraceRouteAckPayload{CommandAckPayload: p.CommandAckPayload{OK: true}, Host: req.Host, IP: req.Host, Family: "IPv4"}
		switch req.Host {
		case "192.0.2.2":
			ack.Hops = []p.TraceRouteHop{{TTL: 1}}
		case "192.0.2.3":
			ack.Hops = []p.TraceRouteHop{{TTL: 1}, {TTL: 2, IP: "10.0.0.1"}}
		}
		return ack
	})
	var route model.NodeRoute
	f.request("POST", fmt.Sprintf("/api/nodes/%d/route/probe", node.ID), "", 200, &route)
	if len(route.Points) != 3 || route.Points[0].Error != p.TraceNoRouterReplies || route.Points[1].Error != p.TraceNoRouterReplies ||
		route.Points[2].Error != "" || route.Points[2].Reached || len(route.Points[2].Hops) != 2 {
		t.Fatalf("silent and partial results: %+v", route.Points)
	}
}
