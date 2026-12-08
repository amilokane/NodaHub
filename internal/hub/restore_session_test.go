package hub

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/orbishub/orbishub/internal/config"
	"github.com/orbishub/orbishub/internal/db"
	"github.com/orbishub/orbishub/internal/model"
	p "github.com/orbishub/orbishub/internal/protocol"
)

func TestRestoreDiscardsPendingLatencyAndPeerReports(t *testing.T) {
	store, err := db.Open(filepath.Join(t.TempDir(), "restore.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	s := NewServer(config.HubConfig{}, store, nil)
	n, err := store.CreateNode(model.Node{Name: "edge", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	settings, err := store.GetAll()
	if err != nil {
		t.Fatal(err)
	}
	settings.LatencyTargets = []model.LatencyTarget{{Name: "same", Host: "example.test", Port: 443, Enabled: true}}
	if err := store.SetManyWithProbeChanges(settings, nil); err != nil {
		t.Fatal(err)
	}
	targets := resolveNodeTargets(settings.LatencyTargets, n)
	ctx := context.Background()
	b, err := store.ExportBackup(ctx)
	if err != nil {
		t.Fatal(err)
	}

	// Simulate an ACK already delivered to a probe, waiting to save while a
	// restore commits. IDs, tokens, and probe targets match across the restore.
	epoch := s.restoreEpoch.Load()
	res := model.NodeLatency{UpdatedAt: time.Now().Unix(), Points: []model.LatencyPointResult{{Name: "same", OK: true}}}
	if _, err := s.saveLatencyIfCurrent(n.ID, targets, res, epoch); err != nil {
		t.Fatal(err)
	}
	if err := s.installBackup(ctx, b); err != nil {
		t.Fatal(err)
	}
	if _, err := s.saveLatencyIfCurrent(n.ID, targets, res, epoch); !errors.Is(err, errProbeAgent) {
		t.Fatalf("stale latency ACK returned %v", err)
	}
	heartbeat, err := p.NewEnvelope(p.Heartbeat, "", p.HeartbeatPayload{})
	if err != nil {
		t.Fatal(err)
	}
	if s.receive(n.ID, &peer{}, heartbeat) {
		t.Fatal("accepted an old session's heartbeat")
	}
	node, err := store.GetNode(n.ID)
	if err != nil {
		t.Fatal(err)
	}
	s.WS.merge(&node)
	history, err := store.QueryLatencyHistory(n.ID, 0)
	if err != nil || node.Latency != nil || len(history) != 0 || node.LastSeenAt != nil {
		t.Fatalf("stale node state after restore: latency=%v history=%v lastSeen=%v err=%v", node.Latency, history, node.LastSeenAt, err)
	}
}
