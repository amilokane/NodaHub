package hub_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/orbishub/orbishub/internal/model"
	p "github.com/orbishub/orbishub/internal/protocol"
)

func TestDashboardConnectionCountAvailability(t *testing.T) {
	f := setup(t)
	f.login("first-password", 200)
	n, err := f.store.CreateNode(model.Node{Name: "mixed", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	ws := userOpsSocket(t, f, n)
	for i, running := range []bool{true, false} {
		// Old Agents send a partial sing-box count without the availability flag.
		heartbeat := p.HeartbeatPayload{ActiveConnections: 3, UpRate: int64(i + 1), Kernels: map[string]p.KernelRuntimeInfo{"xray": {Running: running}}}
		env, err := p.NewEnvelope(p.Heartbeat, "", heartbeat)
		if err != nil {
			t.Fatal(err)
		}
		if err := ws.WriteJSON(env); err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(3 * time.Second)
		for {
			var d model.DashboardSummary
			f.request("GET", "/api/dashboard", "", 200, &d)
			if d.TotalUpRate == heartbeat.UpRate {
				if d.Nodes[0].ConnectionsUnavailable != running || d.ConnectionsUnavailable != running ||
					d.RateSeries[len(d.RateSeries)-1].ConnectionsUnavailable != running || d.ActiveConnections != 3 {
					t.Fatalf("incorrect count availability with Xray running=%t", running)
				}
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("heartbeat not reflected in dashboard")
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
}

func TestNodeInboundCounts(t *testing.T) {
	f := setup(t)
	f.login("first-password", 200)
	type nodeRow struct {
		ID           int64              `json:"id"`
		InboundCount *int               `json:"inbound_count"`
		Kernels      []model.NodeKernel `json:"kernels"`
	}
	var ids []int64
	for _, name := range []string{"two", "one", "empty"} {
		node, err := f.store.CreateNode(model.Node{Name: name, Enabled: true})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, node.ID)
	}
	for _, inbound := range []model.Inbound{
		{NodeID: ids[0], KernelType: "xray", Enabled: true},
		{NodeID: ids[0], KernelType: "singbox", Enabled: false},
		{NodeID: ids[1], KernelType: "xray", Enabled: false},
	} {
		if _, err := f.store.CreateInbound(inbound); err != nil {
			t.Fatal(err)
		}
	}
	for _, kind := range []string{"xray", "singbox"} {
		if err := f.store.UpsertKernel(ids[0], model.NodeKernel{KernelType: kind}); err != nil {
			t.Fatal(err)
		}
	}
	var nodes []nodeRow
	f.request("GET", "/api/nodes", "", 200, &nodes)
	if len(nodes) != len(ids) {
		t.Fatalf("expected %d nodes, got %d", len(ids), len(nodes))
	}
	for i, count := range []int{2, 1, 0} {
		var detail nodeRow
		f.request("GET", fmt.Sprintf("/api/nodes/%d", ids[i]), "", 200, &detail)
		for _, node := range []nodeRow{nodes[i], detail} {
			if node.ID != ids[i] || node.InboundCount == nil || *node.InboundCount != count {
				t.Fatalf("expected node %d with %d inbounds, got %+v", ids[i], count, node)
			}
		}
		if !slices.Equal(nodes[i].Kernels, detail.Kernels) {
			t.Fatalf("kernels differ for node %d", ids[i])
		}
	}
	if len(nodes[0].Kernels) != 2 || nodes[0].Kernels[0].KernelType != "singbox" || nodes[0].Kernels[1].KernelType != "xray" {
		t.Fatalf("unexpected kernel states: %+v", nodes[0].Kernels)
	}
}

func TestDashboardCountsAndTopUsers(t *testing.T) {
	f := setup(t)
	f.login("first-password", 200)
	var empty map[string]json.RawMessage
	f.request("GET", "/api/dashboard", "", 200, &empty)
	for _, field := range []string{"nodes_expiring", "inbounds_enabled", "users_expiring", "users_expiring_14d", "certs_expiring_14d", "certs_failed"} {
		if string(empty[field]) != "0" {
			t.Fatalf("empty dashboard %s = %s, want 0", field, empty[field])
		}
	}
	if string(empty["top_users"]) != "[]" {
		t.Fatalf("empty dashboard top_users = %s, want []", empty["top_users"])
	}

	now := time.Now().UTC()
	past := now.Add(-time.Hour)
	tomorrow := now.Add(24 * time.Hour)
	lastDay := now.Add(14 * 24 * time.Hour)
	later := now.Add(15 * 24 * time.Hour)
	for _, node := range []model.Node{
		{Name: "soon", Enabled: true, ExpireAt: &tomorrow},
		{Name: "last day", Enabled: true, ExpireAt: &lastDay},
		{Name: "disabled", ExpireAt: &tomorrow},
		{Name: "expired", Enabled: true, ExpireAt: &past},
		{Name: "later", Enabled: true, ExpireAt: &later},
		{Name: "permanent", Enabled: true},
	} {
		n, err := f.store.CreateNode(node)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.store.CreateInbound(model.Inbound{NodeID: n.ID, Enabled: node.Enabled}); err != nil {
			t.Fatal(err)
		}
	}
	users := []struct {
		name    string
		enabled bool
		expire  int64
		limit   int64
		used    int64
	}{
		{"soon", true, tomorrow.Unix(), 0, 350},
		{"exhausted", true, tomorrow.Unix(), 700, 700},
		{"expired", true, past.Unix(), 0, 500},
		{"disabled", false, tomorrow.Unix(), 0, 800},
		{"permanent", true, 0, 0, 600},
		{"last day", true, now.Add(7 * 24 * time.Hour).Unix(), 450, 400},
		{"later", true, now.Add(8 * 24 * time.Hour).Unix(), 0, 100},
	}
	for _, u := range users {
		saved, err := f.store.CreateUser(model.User{Username: u.name, Enabled: u.enabled, ExpireAt: u.expire, TrafficLimit: u.limit})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.store.DB.Exec(`UPDATE users SET traffic_used=? WHERE id=?`, u.used, saved.ID); err != nil {
			t.Fatal(err)
		}
	}
	for _, cert := range []model.Certificate{
		{Name: "expires tomorrow", NotAfter: tomorrow.Unix()},
		{Name: "last day with renewal error", NotAfter: lastDay.Unix(), LastError: "renewal failed"},
		{Name: "next month", NotAfter: later.Unix()},
		{Name: "expired", NotAfter: past.Unix()},
		{Name: "expired with error", NotAfter: past.Unix(), LastError: "renewal failed"},
	} {
		if _, err := f.store.CreateCertificate(cert); err != nil {
			t.Fatal(err)
		}
	}
	var d model.DashboardSummary
	f.request("GET", "/api/dashboard", "", 200, &d)
	if d.UsersExpiring14d != 3 || d.CertsExpiring14d != 2 || d.CertsExpiring != 3 || d.CertsFailed != 3 {
		t.Fatalf("14d users=%d, 14d certs=%d, 30d certs=%d, failed certs=%d, want 3, 2, 3, 3",
			d.UsersExpiring14d, d.CertsExpiring14d, d.CertsExpiring, d.CertsFailed)
	}
	if d.NodesExpiring != 2 || d.InboundsEnabled != 5 || d.UsersExpiring != 2 {
		t.Fatalf("nodes_expiring=%d inbounds_enabled=%d users_expiring=%d, want 2, 5, 2", d.NodesExpiring, d.InboundsEnabled, d.UsersExpiring)
	}
	if d.NodesTotal != 6 || d.InboundsTotal != 6 || d.UsersTotal != 7 || d.UsersActive != 4 {
		t.Fatalf("nodes=%d inbounds=%d users=%d active=%d, want 6, 6, 7, 4", d.NodesTotal, d.InboundsTotal, d.UsersTotal, d.UsersActive)
	}
	if len(d.TopUsers) != 5 {
		t.Fatalf("expected 5 top users, got %d", len(d.TopUsers))
	}
	for i, wantIndex := range []int{3, 1, 4, 2, 5} {
		got, want := d.TopUsers[i], users[wantIndex]
		if got.Username != want.name || got.TrafficUsed != want.used {
			t.Fatalf("top_users[%d] = %q (%d), want %q (%d)", i, got.Username, got.TrafficUsed, want.name, want.used)
		}
	}
	if d.UsersExhausted != 1 {
		t.Fatalf("users_exhausted = %d, want 1", d.UsersExhausted)
	}
	if len(d.RateSeries) == 0 {
		t.Fatal("expected initial rate_series sample")
	}
}

func TestDashboardTopologyAuditAndNotifications(t *testing.T) {
	f := setup(t)
	f.login("first-password", 200)

	entryNode, err := f.store.CreateNode(model.Node{Name: "hk-relay", Enabled: true, NodeRole: "relay"})
	if err != nil {
		t.Fatal(err)
	}
	exitNode, err := f.store.CreateNode(model.Node{Name: "tw-res", Enabled: true, NodeRole: "residential"})
	if err != nil {
		t.Fatal(err)
	}
	entryIn, err := f.store.CreateInbound(model.Inbound{NodeID: entryNode.ID, KernelType: "singbox", Name: "hk-in", Protocol: "vless", Port: 443, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	exitIn, err := f.store.CreateInbound(model.Inbound{NodeID: exitNode.ID, KernelType: "singbox", Name: "tw-in", Protocol: "vless", Port: 8443, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	var ext model.ExternalNode
	f.request("POST", "/api/external-nodes", `{"name":"us-ext","protocol":"vless","host":"example.com","port":443,"config_json":"{\"uuid\":\"11111111-1111-1111-1111-111111111111\"}","enabled":true}`, 201, &ext)

	f.request("POST", "/api/relays", fmt.Sprintf(`{"name":"chain-ext","mode":"client_chain","entry_inbound_id":%d,"exit_type":"external","exit_external_id":%d,"enabled":true}`, entryIn.ID, ext.ID), 201, nil)
	f.request("POST", "/api/relays", fmt.Sprintf(`{"name":"detour-res","mode":"server_detour","entry_inbound_id":%d,"exit_type":"inbound","exit_inbound_id":%d,"enabled":true}`, entryIn.ID, exitIn.ID), 201, nil)

	u, err := f.store.CreateUser(model.User{Username: "alice", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().Unix()
	for i, ip := range []string{"203.0.113.1", "203.0.113.2", "203.0.113.1"} {
		if err := f.store.RecordSubPull(model.SubPullLog{
			UserID: u.ID, ClientIP: ip, UserAgent: "Mihomo/1.18", Format: "mihomo", EndpointCount: 4, PulledAt: now - int64(i*10),
		}, u.SubToken); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.store.AddNotificationLog(model.NotificationLog{
		EventType: "host_offline", TargetKey: "node:1", Title: "Host offline", Message: "hk-relay offline", Status: "sent", CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	var d model.DashboardSummary
	f.request("GET", "/api/dashboard", "", 200, &d)
	if d.ExternalNodesTotal != 1 || d.ExternalNodesEnabled != 1 {
		t.Fatalf("external nodes = %d/%d, want 1/1", d.ExternalNodesEnabled, d.ExternalNodesTotal)
	}
	if d.RelaysTotal != 2 || d.RelaysEnabled != 2 || d.RelaysBroken != 2 {
		t.Fatalf("relays = %d/%d broken=%d, want 2/2 broken=2 (entry offline)", d.RelaysEnabled, d.RelaysTotal, d.RelaysBroken)
	}
	if d.Relays[0].Issue != "entry_offline" {
		t.Fatalf("relay[0] issue = %q, want entry_offline", d.Relays[0].Issue)
	}
	if d.Pulls24h != 3 || d.PullIPs24h != 2 || len(d.RecentPulls) != 3 || d.RecentPulls[0].UniqueIPs24h != 2 {
		t.Fatalf("pulls24h=%d ips24h=%d recent=%+v", d.Pulls24h, d.PullIPs24h, d.RecentPulls)
	}
	if len(d.RecentNotifications) != 1 || d.RecentNotifications[0].EventType != "host_offline" {
		t.Fatalf("recent_notifications = %+v", d.RecentNotifications)
	}
}
