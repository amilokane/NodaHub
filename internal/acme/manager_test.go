package acme

import (
	"context"
	"crypto/ecdsa"
	"crypto/tls"
	"github.com/orbishub/orbishub/internal/model"
	"net/http/httptest"
	"testing"
	"time"
)

func TestCertificateMaterial(t *testing.T) {
	var issuer LegoIssuer
	c := model.Certificate{Provider: "self_signed", Domain: "proxy.example", SANDomains: []string{"alt.example", "127.0.0.1"}}
	if e := issuer.Issue(context.Background(), &c); e != nil {
		t.Fatal(e)
	}
	pair, e := tls.X509KeyPair([]byte(c.CertPEM), []byte(c.KeyPEM))
	if e != nil {
		t.Fatal(e)
	}
	if pair.PrivateKey.(*ecdsa.PrivateKey).Curve.Params().BitSize != 256 || time.Until(time.Unix(c.NotAfter, 0)) < 364*24*time.Hour {
		t.Fatal("unexpected key or validity")
	}
	for _, host := range append(c.SANDomains, c.Domain) {
		if e = pair.Leaf.VerifyHostname(host); e != nil {
			t.Fatal(e)
		}
	}
	other := c
	if e = issuer.Issue(context.Background(), &other); e != nil {
		t.Fatal(e)
	}
	c.Provider = "manual"
	if e = issuer.Issue(context.Background(), &c); e != nil {
		t.Fatal(e)
	}
	mismatch := c
	mismatch.Domain = "other.example"
	if issuer.Issue(context.Background(), &mismatch) == nil {
		t.Fatal("accepted wrong certificate domain")
	}
	mismatch = c
	mismatch.SANDomains = []string{"missing.example"}
	if issuer.Issue(context.Background(), &mismatch) == nil {
		t.Fatal("accepted wrong SAN")
	}
	c.KeyPEM = other.KeyPEM
	if issuer.Issue(context.Background(), &c) == nil {
		t.Fatal("accepted mismatched key")
	}
}
func TestChallengeLifecycle(t *testing.T) {
	var h HTTP01ChallengeHandler
	r := httptest.NewRequest("GET", "/.well-known/acme-challenge/abc", nil)
	h.Present("domain", "abc", "answer")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 || w.Body.String() != "answer" {
		t.Fatal(w)
	}
	h.CleanUp("domain", "abc", "answer")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 404 {
		t.Fatal(w)
	}
}
