package db

import (
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/orbishub/orbishub/internal/model"
	p "github.com/orbishub/orbishub/internal/protocol"
)

func TestTuningRestartAndRestoredIdentity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hub.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	n, err := s.CreateNode(model.Node{Enabled: true, Name: "original host"})
	if err != nil {
		t.Fatal(err)
	}
	op := p.TuningOperation{ID: uuid.NewString(), Action: "apply", State: "queued", StartedAt: time.Now().Unix()}
	if _, created, err := s.CreateTuning(n.ID, op, "admin"); err != nil || !created {
		t.Fatal(created, err)
	}
	op.State = "awaiting_confirm"
	if err := s.UpdateTuning(n.ID, op); err != nil {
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
	if err := s.InterruptTuning(); err != nil {
		t.Fatal(err)
	}
	record, err := s.LatestTuning(n.ID)
	if err != nil || record.Admin != "admin" || record.ID != op.ID || record.State != "unconfirmed" {
		t.Fatal(record, err)
	}
	op.State = "rolled_back"
	if err := s.UpdateTuning(n.ID, op); err != nil {
		t.Fatal(err)
	}
	op.State = "awaiting_confirm"
	if err := s.UpdateTuning(n.ID, op); err != nil {
		t.Fatal(err)
	}
	record, err = s.LatestTuning(n.ID)
	if err != nil || record.State != "rolled_back" {
		t.Fatal(record, err)
	}

	backup, err := s.ExportBackup(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err = s.RestoreBackup(t.Context(), backup); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetNode(n.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.TuningByID(n.ID, op.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("operation unexpectedly followed a restored identity: %v", err)
	}
}
