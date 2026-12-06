package acme

import (
	"crypto/x509"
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
