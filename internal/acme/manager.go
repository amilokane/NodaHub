package acme

import (
	"cmp"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/go-acme/lego/v4/certificate"
	"github.com/go-acme/lego/v4/challenge"
	"github.com/go-acme/lego/v4/lego"
	"github.com/go-acme/lego/v4/providers/dns/alidns"
	"github.com/go-acme/lego/v4/providers/dns/cloudflare"
	"github.com/go-acme/lego/v4/providers/dns/dnspod"
	"github.com/go-acme/lego/v4/registration"
	local "github.com/nodahub/nodahub/internal/crypto"
	"github.com/nodahub/nodahub/internal/model"
	"net/http"
	"strings"
	"sync"
	"time"
)

type HTTP01ChallengeHandler struct{ tokens sync.Map }

func (h *HTTP01ChallengeHandler) Present(domain, token, key string) error {
	h.tokens.Store(token, key)
	return nil
}
func (h *HTTP01ChallengeHandler) CleanUp(domain, token, key string) error {
	h.tokens.Delete(token)
	return nil
}
func (h *HTTP01ChallengeHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	token, ok := strings.CutPrefix(r.URL.Path, "/.well-known/acme-challenge/")
	v, found := h.tokens.Load(token)
	if !ok || !found {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/plain")
	w.Write([]byte(v.(string)))
}

type Issuer interface {
	Issue(*model.Certificate) error
}
type LegoIssuer struct {
	HTTP01ChallengeHandler
	mu       sync.Mutex
	accounts map[string]*account
}
type account struct {
	email string
	key   crypto.PrivateKey
	reg   *registration.Resource
}

func (a *account) GetEmail() string                        { return a.email }
func (a *account) GetPrivateKey() crypto.PrivateKey        { return a.key }
func (a *account) GetRegistration() *registration.Resource { return a.reg }
func (i *LegoIssuer) client(email string) (*lego.Client, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	a := i.accounts[email]
	if a == nil {
		k, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if e != nil {
			return nil, e
		}
		a = &account{email: email, key: k}
	}
	client, e := lego.NewClient(lego.NewConfig(a))
	if e != nil {
		return nil, e
	}
	if a.reg == nil {
		a.reg, e = client.Registration.Register(registration.RegisterOptions{TermsOfServiceAgreed: true})
		if e != nil {
			return nil, e
		}
		if i.accounts == nil {
			i.accounts = map[string]*account{}
		}
		i.accounts[email] = a
	}
	return client, nil
}
func dnsProvider(kind, raw string) (challenge.Provider, error) {
	var d map[string]string
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		return nil, err
	}
	if kind == "dns-01" {
		kind = d["provider"]
	}
	switch kind {
	case "cloudflare":
		c := cloudflare.NewDefaultConfig()
		c.AuthToken = cmp.Or(d["api_token"], d["CF_DNS_API_TOKEN"])
		c.ZoneToken = d["zone_token"]
		return cloudflare.NewDNSProviderConfig(c)
	case "alidns":
		c := alidns.NewDefaultConfig()
		c.APIKey = cmp.Or(d["access_key_id"], d["ALICLOUD_ACCESS_KEY"])
		c.SecretKey = cmp.Or(d["access_key_secret"], d["ALICLOUD_SECRET_KEY"])
		return alidns.NewDNSProviderConfig(c)
	case "dnspod":
		c := dnspod.NewDefaultConfig()
		c.LoginToken = cmp.Or(d["login_token"], d["DNSPOD_API_KEY"])
		return dnspod.NewDNSProviderConfig(c)
	}
	return nil, errors.New("unsupported DNS provider")
}
func (i *LegoIssuer) Issue(c *model.Certificate) error {
	switch c.Provider {
	case "manual":
	case "self_signed":
		cert, key, e := local.SelfSigned(c.Domain, 365*24*time.Hour, c.SANDomains...)
		if e != nil {
			return e
		}
		c.CertPEM, c.KeyPEM = string(cert), string(key)
	case "acme":
		client, e := i.client(c.ACMEEmail)
		if e != nil {
			return fmt.Errorf("ACME account registration failed: %w", e)
		}
		switch c.ACMEChallenge {
		case "http-01":
			e = client.Challenge.SetHTTP01Provider(i)
		case "dns-01", "cloudflare", "alidns", "dnspod":
			var p challenge.Provider
			p, e = dnsProvider(c.ACMEChallenge, c.DNSConfigJSON)
			if e == nil {
				e = client.Challenge.SetDNS01Provider(p)
			}
		default:
			return errors.New("unsupported ACME challenge")
		}
		if e != nil {
			return fmt.Errorf("invalid challenge configuration: %w", e)
		}
		r, e := client.Certificate.Obtain(certificate.ObtainRequest{Domains: append([]string{c.Domain}, c.SANDomains...), Bundle: true})
		if e != nil {
			return fmt.Errorf("ACME issuance failed: %w", e)
		}
		c.CertPEM, c.KeyPEM = string(r.Certificate), string(r.PrivateKey)
	default:
		return errors.New("unsupported certificate provider")
	}
	pair, e := tls.X509KeyPair([]byte(c.CertPEM), []byte(c.KeyPEM))
	if e != nil {
		return errors.New("invalid certificate/key pair")
	}
	leaf, e := x509.ParseCertificate(pair.Certificate[0])
	if e != nil {
		return e
	}
	c.NotAfter = leaf.NotAfter.Unix()
	return nil
}
