package acme

import (
	"cmp"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/go-acme/lego/v4/challenge"
	"github.com/go-acme/lego/v4/providers/dns/alidns"
	"github.com/go-acme/lego/v4/providers/dns/cloudflare"
	"github.com/go-acme/lego/v4/providers/dns/dnspod"
	"github.com/go-acme/lego/v4/registration"
	local "github.com/nodahub/nodahub/internal/crypto"
	"github.com/nodahub/nodahub/internal/model"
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
	Issue(context.Context, *model.Certificate) error
}
type LegoIssuer struct {
	HTTP01ChallengeHandler
	dataDir  string
	mu       sync.Mutex
	accounts map[string]*ecdsa.PrivateKey
}

func NewLegoIssuer(dataDir string) *LegoIssuer {
	return &LegoIssuer{dataDir: dataDir}
}

type account struct {
	email string
	key   crypto.PrivateKey
	reg   *registration.Resource
}

func (a *account) GetEmail() string                        { return a.email }
func (a *account) GetPrivateKey() crypto.PrivateKey        { return a.key }
func (a *account) GetRegistration() *registration.Resource { return a.reg }
func (i *LegoIssuer) accountKey(email string) (*ecdsa.PrivateKey, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if key := i.accounts[email]; key != nil {
		return key, nil
	}
	var keyPath string
	if i.dataDir != "" {
		sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(email))))
		keyPath = filepath.Join(i.dataDir, "acme-accounts", hex.EncodeToString(sum[:16])+".key")
		if raw, err := os.ReadFile(keyPath); err == nil {
			if blk, _ := pem.Decode(raw); blk != nil {
				if parsed, err := x509.ParseECPrivateKey(blk.Bytes); err == nil {
					if i.accounts == nil {
						i.accounts = make(map[string]*ecdsa.PrivateKey)
					}
					i.accounts[email] = parsed
					return parsed, nil
				}
			}
		}
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	if keyPath != "" {
		if der, err := x509.MarshalECPrivateKey(key); err == nil {
			dir := filepath.Dir(keyPath)
			if err := os.MkdirAll(dir, 0700); err == nil {
				if tmp, err := os.CreateTemp(dir, "acct-*.tmp"); err == nil {
					_ = tmp.Chmod(0600)
					pemBytes := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der})
					_, werr := tmp.Write(pemBytes)
					cerr := tmp.Close()
					if werr == nil && cerr == nil {
						_ = os.Rename(tmp.Name(), keyPath)
					} else {
						_ = os.Remove(tmp.Name())
					}
				}
			}
		}
	}
	if i.accounts == nil {
		i.accounts = make(map[string]*ecdsa.PrivateKey)
	}
	i.accounts[email] = key
	return key, nil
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
func (i *LegoIssuer) Issue(ctx context.Context, c *model.Certificate) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	switch c.Provider {
	case "manual":
	case "self_signed":
		cert, key, e := local.SelfSigned(c.Domain, 365*24*time.Hour, c.SANDomains...)
		if e != nil {
			return e
		}
		c.CertPEM, c.KeyPEM = string(cert), string(key)
	case "acme":
		cert, key, e := i.obtain(ctx, c)
		if e != nil {
			return e
		}
		c.CertPEM, c.KeyPEM = cert, key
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
	now := time.Now()
	if now.Before(leaf.NotBefore) || !now.Before(leaf.NotAfter) {
		return errors.New("certificate is outside its validity period")
	}
	for _, name := range append([]string{c.Domain}, c.SANDomains...) {
		if strings.HasPrefix(name, "*.") && slices.ContainsFunc(leaf.DNSNames, func(s string) bool { return strings.EqualFold(s, name) }) {
			continue
		}
		if err := leaf.VerifyHostname(name); err != nil {
			return fmt.Errorf("certificate does not cover %q", name)
		}
	}
	c.NotAfter = leaf.NotAfter.Unix()
	return nil
}
