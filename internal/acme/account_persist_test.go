package acme

import (
	"crypto/x509"
	"os"
	"path/filepath"
	"testing"
)

func TestLegoIssuerPersistsAccountKey(t *testing.T) {
	dir := t.TempDir()
	first := NewLegoIssuer(dir)
	k1, err := first.accountKey("ops@example.com")
	if err != nil {
		t.Fatal(err)
	}
	second := NewLegoIssuer(dir)
	k2, err := second.accountKey("OPS@example.com")
	if err != nil {
		t.Fatal(err)
	}
	b1, err := x509.MarshalECPrivateKey(k1)
	if err != nil {
		t.Fatal(err)
	}
	b2, err := x509.MarshalECPrivateKey(k2)
	if err != nil {
		t.Fatal(err)
	}
	if string(b1) != string(b2) {
		t.Fatal("ACME account key was not persisted across restarts")
	}
}

func TestAccountKeyRequiresDurableStorage(t *testing.T) {
	dir := t.TempDir()
	keys := filepath.Join(dir, "acme-accounts")
	if err := os.WriteFile(keys, nil, 0600); err != nil {
		t.Fatal(err)
	}
	issuer := NewLegoIssuer(dir)
	if _, err := issuer.accountKey("ops@example.test"); err == nil {
		t.Fatal("unwritable key store accepted")
	}
	if err := os.Remove(keys); err != nil {
		t.Fatal(err)
	}
	if _, err := issuer.accountKey("ops@example.test"); err != nil {
		t.Fatal(err)
	}
	files, err := os.ReadDir(keys)
	if err != nil || len(files) != 1 {
		t.Fatalf("persisted keys: %v, %v", files, err)
	}
	path := filepath.Join(keys, files[0].Name())
	if err := os.WriteFile(path, []byte("damaged"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewLegoIssuer(dir).accountKey("ops@example.test"); err == nil {
		t.Fatal("corrupt key accepted")
	}
	raw, err := os.ReadFile(path)
	if err != nil || string(raw) != "damaged" {
		t.Fatal("existing account key overwritten", err)
	}
}
