package crypto

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"golang.org/x/crypto/curve25519"
	"testing"
	"time"
)

func TestCredentials(t *testing.T) {
	h, e := HashPassword("secret")
	if e != nil || !CheckPassword(h, "secret") || CheckPassword(h, "other") {
		t.Fatal("bcrypt")
	}
	key := RandomHex(32)
	if len(key) != 64 {
		t.Fatal("token size")
	}
	tok, e := IssueJWT(key, 7, "admin", "session", time.Hour)
	if e != nil {
		t.Fatal(e)
	}
	c, e := ParseJWT(key, tok)
	if e != nil || c.AdminID != 7 || c.Username != "admin" {
		t.Fatal(c, e)
	}
	if _, e = ParseJWT("other", tok); e == nil {
		t.Fatal("wrong signature accepted")
	}
	tok, _ = IssueJWT(key, 7, "admin", "session", -time.Hour)
	if _, e = ParseJWT(key, tok); e == nil {
		t.Fatal("expired JWT accepted")
	}
}
func TestKeyMaterial(t *testing.T) {
	priv, pub, e := RealityKeyPair()
	if e != nil {
		t.Fatal(e)
	}
	k, e := base64.RawURLEncoding.DecodeString(priv)
	if e != nil {
		t.Fatal(e)
	}
	want, e := curve25519.X25519(k, curve25519.Basepoint)
	got, e2 := base64.RawURLEncoding.DecodeString(pub)
	if e != nil || e2 != nil || !bytes.Equal(want, got) {
		t.Fatal("invalid public key")
	}
	for _, n := range []int{16, 32} {
		s, e := SS2022PSK(n)
		b, e2 := base64.StdEncoding.DecodeString(s)
		if e != nil || e2 != nil || len(b) != n {
			t.Fatal(n, e, e2)
		}
	}
	if _, e := SS2022PSK(12); e == nil {
		t.Fatal("bad size accepted")
	}
	cert, key, e := SelfSigned("localhost", time.Hour)
	if e != nil {
		t.Fatal(e)
	}
	pair, e := tls.X509KeyPair(cert, key)
	if e != nil {
		t.Fatal(e)
	}
	leaf, e := x509.ParseCertificate(pair.Certificate[0])
	if e != nil {
		t.Fatal(e)
	}
	if leaf.VerifyHostname("localhost") != nil || leaf.CheckSignature(leaf.SignatureAlgorithm, leaf.RawTBSCertificate, leaf.Signature) != nil {
		t.Fatal("invalid self-signed certificate")
	}
}
