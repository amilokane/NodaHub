package db

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/orbishub/orbishub/internal/model"
)

func TestRestoreRetainsPendingStopTokens(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "restore.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	create := func(name, pending string) model.Node {
		t.Helper()
		node, err := s.CreateNode(model.Node{Name: name, Enabled: pending == "", PendingAction: pending})
		if err != nil {
			t.Fatal(err)
		}
		return node
	}
	check := func(n model.Node, want bool) {
		t.Helper()
		if got, err := s.IsPendingStopToken(n.Token); err != nil || got != want {
			t.Fatalf("%s pending = %v, want %v, error = %v", n.Name, got, want, err)
		}
	}
	empty, err := s.ExportBackup(ctx)
	if err != nil {
		t.Fatal(err)
	}
	offline := create("offline", "")
	if err := s.UpdateLastSeenAndMeta(offline.ID, "linux", "amd64", "v1"); err != nil {
		t.Fatal(err)
	}
	active, err := s.ExportBackup(ctx)
	if err != nil {
		t.Fatal(err)
	}
	deleting := create("deleting", "delete")
	connecting := create("connecting", "")
	unused := create("unused", "")

	// A valid JSON row can fail late on an SQL constraint. Any planned
	// stop-only handshakes must roll back alongside the replaced rows.
	bad := *active
	badData := *bad.Data
	badData.Nodes = []BackupRow{badData.Nodes[0], badData.Nodes[0]}
	bad.Data, bad.Counts = &badData, nil
	if err := s.RestoreBackup(ctx, &bad, connecting.Token); !errors.Is(err, ErrInvalidBackup) {
		t.Fatalf("duplicate node in backup: %v", err)
	}
	for _, n := range []model.Node{offline, deleting, connecting, unused} {
		check(n, false)
		if _, err := s.GetNode(n.ID); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.RestoreBackup(ctx, empty, connecting.Token); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	s = reopened
	for _, n := range []model.Node{offline, deleting, connecting} {
		check(n, true)
	}
	check(unused, false)
	// An identity can be reactivated on a different row. A later restore
	// removes only that token from the union of unfinished stops.
	active.Data.Nodes[0]["id"] = unused.ID
	if err := s.RestoreBackup(ctx, active); err != nil {
		t.Fatal(err)
	}
	check(offline, false)
	check(deleting, true)
	check(connecting, true)
	if n, err := s.GetByToken(offline.Token); err != nil || n.ID != unused.ID || !n.Enabled {
		t.Fatal("restored identity missing", err)
	}
	if err := s.ConfirmPendingStopToken(connecting.Token); err != nil {
		t.Fatal(err)
	}
	check(connecting, false)
	check(deleting, true)
}

func TestRestoreDisabledTokenRequiresStop(t *testing.T) {
	ctx := context.Background()
	s, err := Open(filepath.Join(t.TempDir(), "disabled.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	n, err := s.CreateNode(model.Node{Name: "edge", StopConfirmed: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateLastSeenAndMeta(n.ID, "linux", "amd64", "v1"); err != nil {
		t.Fatal(err)
	}
	disabled, err := s.ExportBackup(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.RestoreBackup(ctx, disabled); err != nil {
		t.Fatal(err)
	}
	if current, err := s.GetNode(n.ID); err != nil || !current.StopConfirmed || current.PendingAction != "" {
		t.Fatal("identical disabled snapshot lost a confirmed stop", err)
	}
	n.Enabled, n.StopConfirmed = true, false
	if err := s.UpdateNode(n); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateLastSeenAndMeta(n.ID, "linux", "amd64", "v1"); err != nil {
		t.Fatal(err)
	}
	if err := s.RestoreBackup(ctx, disabled); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetByToken(n.Token)
	if err != nil || got.Enabled || got.PendingAction != "disable" || got.StopConfirmed {
		t.Fatalf("restored disabled node: enabled=%t, pending=%q, confirmed=%t, err=%v", got.Enabled, got.PendingAction, got.StopConfirmed, err)
	}
	if pending, err := s.IsPendingStopToken(n.Token); err != nil || pending {
		t.Fatal("node and retired identity both own token", err)
	}
}
