package db

import (
	"database/sql"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"

	"github.com/orbishub/orbishub/internal/model"
)

func TestLatencyMigrationForDeployedSchemas(t *testing.T) {
	for _, version := range []int{2, 3, 4, 5} {
		t.Run("v"+strconv.Itoa(version), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "existing.db")
			legacy, err := sql.Open("sqlite", path)
			if err != nil {
				t.Fatal(err)
			}
			defer legacy.Close()
			if _, err := legacy.Exec(schema + `
				CREATE TABLE schema_migrations(version INTEGER PRIMARY KEY);
				INSERT INTO schema_migrations VALUES(2);
				INSERT INTO certificates(name,domain,created_at,updated_at)
				VALUES('existing','edge.example',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);`); err != nil {
				t.Fatal(err)
			}
			if version >= 3 {
				if _, err := legacy.Exec(`ALTER TABLE certificates ADD COLUMN acme_email TEXT NOT NULL DEFAULT '';
					INSERT INTO schema_migrations VALUES(3)`); err != nil {
					t.Fatal(err)
				}
			}
			if version >= 4 {
				if _, err := legacy.Exec(latencySchema + `INSERT INTO schema_migrations VALUES(4);
					INSERT INTO settings VALUES('telegram_config','{"chat_id":"existing"}');`); err != nil {
					t.Fatal(err)
				}
			}
			if version == 5 {
				if _, err := legacy.Exec(schemaV5); err != nil {
					t.Fatal(err)
				}
			}
			if err := legacy.Close(); err != nil {
				t.Fatal(err)
			}
			s, err := Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			checkSchema(t, s)
			var telegram string
			wantTelegram := "{}"
			if version >= 4 {
				wantTelegram = `{"chat_id":"existing"}`
			}
			if err := s.DB.QueryRow(`SELECT value FROM settings WHERE key='telegram_config'`).Scan(&telegram); err != nil || telegram != wantTelegram {
				t.Fatalf("telegram_config = %q, want %q, err = %v", telegram, wantTelegram, err)
			}
			var name, email string
			if err := s.DB.QueryRow(`SELECT name,acme_email FROM certificates`).Scan(&name, &email); err != nil || name != "existing" {
				t.Fatalf("migrated certificate %q: %v", name, err)
			}
			n, err := s.CreateNode(model.Node{Name: "test"})
			if err != nil {
				t.Fatal(err)
			}
			if err := s.InsertLatencySamples(n.ID, model.NodeLatency{UpdatedAt: 1, Points: []model.LatencyPointResult{{Name: "one", OK: true}}}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestLatencySamplesAndLatestCommitTogether(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "nodes.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	node, err := s.CreateNode(model.Node{Name: "edge"})
	if err != nil {
		t.Fatal(err)
	}
	first := model.NodeLatency{UpdatedAt: 12345, Points: []model.LatencyPointResult{
		{Name: "alpha", OK: true, LatencyMs: 2}, {Name: "beta", OK: true, LatencyMs: 4},
	}}
	second := model.NodeLatency{UpdatedAt: first.UpdatedAt, Points: []model.LatencyPointResult{
		{Name: "beta", LossPct: 100, Error: "timeout"},
	}}
	for _, batch := range []model.NodeLatency{first, second} {
		if err := s.InsertLatencySamples(node.ID, batch); err != nil {
			t.Fatal(err)
		}
	}
	// Fail the final write after all of the new history rows have been inserted.
	_, err = s.DB.Exec(`CREATE TRIGGER fail_snapshot BEFORE UPDATE ON node_latency_latest
		BEGIN SELECT RAISE(ABORT, 'snapshot failed'); END`)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.InsertLatencySamples(node.ID, first); err == nil {
		t.Fatal("expected snapshot write to fail")
	}
	latest, err := s.LatestLatencyByNode()
	if err != nil || !reflect.DeepEqual(latest[node.ID], second) {
		t.Fatalf("latest = %+v, err = %v", latest, err)
	}
	if err := s.InsertLatencySamples(node.ID, model.NodeLatency{}); err != nil {
		t.Fatal(err)
	}
	latest, err = s.LatestLatencyByNode()
	if err != nil || len(latest) != 0 {
		t.Fatalf("cleared latest = %+v, err = %v", latest, err)
	}
	history, err := s.QueryLatencyHistory(node.ID, first.UpdatedAt)
	want := []LatencySample{
		{SampledAt: first.UpdatedAt, TargetName: "alpha", OK: true, LatencyMs: 2},
		{SampledAt: first.UpdatedAt, TargetName: "beta", OK: true, LatencyMs: 4},
		{SampledAt: second.UpdatedAt, TargetName: "beta", LossPct: 100},
	}
	if err != nil || !reflect.DeepEqual(history, want) {
		t.Fatalf("history = %+v, err = %v", history, err)
	}
}

func TestLatencyEndpointMigrationForExistingV7(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	n, err := s.CreateNode(model.Node{Name: "offline"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.InsertLatencySamples(n.ID, model.NodeLatency{UpdatedAt: 123, Points: []model.LatencyPointResult{{Name: "same", LatencyMs: 80}}}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.DB.Exec(`ALTER TABLE node_latency_history DROP COLUMN endpoint`); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	old, err := s.QueryLatencyHistory(n.ID, 0)
	if err != nil || len(old) != 1 || old[0].Endpoint != "" || old[0].LatencyMs != 80 {
		t.Fatalf("legacy history %+v, err=%v", old, err)
	}
	if latest, err := s.LatestLatencyByNode(); err != nil || len(latest) != 0 {
		t.Fatalf("legacy snapshot %+v, err=%v", latest, err)
	}
}
