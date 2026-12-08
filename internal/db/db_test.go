package db

import (
	"database/sql"
	"errors"
	"github.com/orbishub/orbishub/internal/model"
	"path/filepath"
	"testing"
)

func TestStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "db")
	s, e := Open(path)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	s, e = Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	checkSchema(t, s)
	for _, name := range []string{"schema_migrations", "admins", "nodes", "node_kernels", "certificates", "users", "inbounds", "traffic_hourly", "sub_templates", "settings"} {
		var n int
		if e = s.DB.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table' AND name=?`, name).Scan(&n); e != nil || n != 1 {
			t.Fatal(name, n, e)
		}
	}
	for pragma, want := range map[string]string{"journal_mode": "wal", "busy_timeout": "5000", "foreign_keys": "1"} {
		var v string
		if e = s.DB.QueryRow("PRAGMA " + pragma).Scan(&v); e != nil || v != want {
			t.Fatal(pragma, v, e)
		}
	}
	n, e := s.CreateNode(model.Node{Name: "one", Enabled: true})
	if e != nil || len(n.Token) != 64 {
		t.Fatal(n, e)
	}
	n.Name = "two"
	if e = s.UpdateNode(n); e != nil {
		t.Fatal(e)
	}
	k := model.NodeKernel{KernelType: "test", Running: true}
	if e = s.UpsertKernel(n.ID, k); e != nil {
		t.Fatal(e)
	}
	if e = s.UpdateLastSeenAndMeta(n.ID, "linux", "amd64", "1"); e != nil {
		t.Fatal(e)
	}
	list, e := s.ListNodes()
	if e != nil || len(list) != 1 || list[0].Name != "two" || list[0].LastSeenAt == nil || len(list[0].Kernels) != 1 || list[0].Kernels[0] != k {
		t.Fatal(list, e)
	}
	token, e := s.ResetToken(n.ID)
	if e != nil || token == n.Token {
		t.Fatal(e)
	}
	if _, e = s.GetByToken(n.Token); !errors.Is(e, sql.ErrNoRows) {
		t.Fatal(e)
	}
	if v, e := s.GetByToken(token); e != nil || v.ID != n.ID {
		t.Fatal(v, e)
	}
	if e = s.DeleteNode(n.ID); e != nil {
		t.Fatal(e)
	}
	if ks, e := s.ListKernels(n.ID); e != nil || len(ks) != 0 {
		t.Fatal(ks, e)
	}
	m, e := s.GetAll()
	if e != nil || m.SubPath != "sub" || m.DefaultTheme != "system" || m.TrafficRetentionDays != 365 {
		t.Fatal(m, e)
	}
	m.SubPath = "feed"
	if e = s.SetManyWithProbeChanges(m, nil); e != nil {
		t.Fatal(e)
	}
	m, e = s.GetAll()
	if e != nil || m.SubPath != "feed" || m.DefaultTheme != "system" {
		t.Fatal(m, e)
	}
}

func checkSchema(t *testing.T, s *Store) {
	t.Helper()
	var version, tables, indexes int
	err := s.DB.QueryRow(`SELECT (SELECT MAX(version) FROM schema_migrations),
		(SELECT count(*) FROM sqlite_master WHERE type='table' AND name IN ('notification_logs','sub_pull_logs','external_nodes','relays','node_routes','pending_stop_tokens')),
		(SELECT count(*) FROM sqlite_master WHERE type='index' AND name IN ('idx_notify_created','idx_notify_event_key','idx_sub_pull_user_time'))`).
		Scan(&version, &tables, &indexes)
	if err != nil || version != SchemaVersion || tables != 6 || indexes != 3 {
		t.Fatalf("schema: version=%d, tables=%d, indexes=%d, err=%v", version, tables, indexes, err)
	}
}

func TestRejectNewerSchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "future.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(`INSERT INTO schema_migrations VALUES(?)`, SchemaVersion+1); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if s, err = Open(path); err == nil {
		s.Close()
		t.Fatal("accepted database from a newer version")
	}
}
