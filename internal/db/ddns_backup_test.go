package db

import (
	"bytes"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"

	"github.com/orbishub/orbishub/internal/model"
)

func TestBackupRoundTripNodeDDNSSecrets(t *testing.T) {
	ctx := t.Context()
	src, err := Open(filepath.Join(t.TempDir(), "src.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { src.Close() })

	node, err := src.CreateNode(model.Node{Name: "Home-DDNS", Host: "home.example.com", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	secretJSON := `{"api_token":"cf-secret-123"}`
	if err := src.SetNodeDDNS(node.ID, &model.NodeDDNSConfig{
		Enabled:         true,
		Mode:            "dns_record",
		IPFamily:        "ipv4",
		IntervalMinutes: 5,
		DNSProvider:     "cloudflare",
		RecordDomain:    "home.example.com",
		DNSConfigured:   true,
	}, &secretJSON); err != nil {
		t.Fatal(err)
	}

	exported, err := src.ExportBackup(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(exported.Data.NodeDDNSSecrets) != 1 || exported.Counts["node_ddns_secrets"] != 1 {
		t.Fatalf("expected 1 exported DDNS secret, got data=%+v counts=%+v", exported.Data.NodeDDNSSecrets, exported.Counts)
	}

	raw, err := json.Marshal(exported)
	if err != nil {
		t.Fatal(err)
	}
	var decoded Backup
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&decoded); err != nil {
		t.Fatal(err)
	}

	dst, err := Open(filepath.Join(t.TempDir(), "dst.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { dst.Close() })
	if err := dst.RestoreBackup(ctx, &decoded); err != nil {
		t.Fatalf("restore failed: %v", err)
	}
	got, err := dst.GetNodeDDNSSecret(node.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got != secretJSON {
		t.Fatalf("expected restored secret %q, got %q", secretJSON, got)
	}

	// Corrupt count must be rejected.
	decoded.Counts["node_ddns_secrets"] = 99
	if err := dst.RestoreBackup(ctx, &decoded); !errors.Is(err, ErrInvalidBackup) {
		t.Fatalf("expected ErrInvalidBackup for mismatched count, got %v", err)
	}
}
