package hub_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/nodahub/nodahub/internal/model"
)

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
	for _, field := range []string{"nodes_expiring", "inbounds_enabled", "users_expiring"} {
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
		saved, err := f.store.SaveUser(model.User{Username: u.name, Enabled: u.enabled, ExpireAt: u.expire, TrafficLimit: u.limit})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.store.DB.Exec(`UPDATE users SET traffic_used=? WHERE id=?`, u.used, saved.ID); err != nil {
			t.Fatal(err)
		}
	}
	var d model.DashboardSummary
	f.request("GET", "/api/dashboard", "", 200, &d)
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
}
