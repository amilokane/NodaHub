package hub

import (
	"encoding/json"
	"github.com/go-chi/chi/v5"
	"github.com/nodahub/nodahub/internal/db"
	"github.com/nodahub/nodahub/internal/model"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

func (s *Server) certRoutes(a chi.Router) {
	a.Get("/api/certificates", func(w http.ResponseWriter, r *http.Request) { v, e := s.store.ListCertificates(); result(w, v, e) })
	a.Post("/api/certificates", s.certificate)
	a.Put("/api/certificates/{id}", s.certificate)
	a.Delete("/api/certificates/{id}", s.certificate)
	a.Post("/api/certificates/{id}/renew", s.certificate)
}
func (s *Server) pushRefs(refs []db.NodeKernelRef) {
	for _, r := range refs {
		s.backgroundSync(r.NodeID, r.KernelType)
	}
}
func renewalReason(c model.Certificate, err error) string {
	msg := err.Error()
	var dns map[string]string
	_ = json.Unmarshal([]byte(c.DNSConfigJSON), &dns)
	secrets := append(slices.Collect(maps.Values(dns)), c.KeyPEM, c.CertPEM)
	slices.SortFunc(secrets, func(a, b string) int { return len(b) - len(a) })
	for _, secret := range secrets {
		if secret != "" {
			msg = strings.ReplaceAll(msg, secret, "[redacted]")
		}
	}
	if i := strings.Index(msg, "-----BEGIN"); i >= 0 {
		msg = msg[:i] + "[redacted]"
	}
	msg = credentialPattern.ReplaceAllString(msg, "$1=[redacted]")
	rs := []rune(msg)
	return string(rs[:min(len(rs), 240)])
}

var credentialPattern = regexp.MustCompile(`(?i)(authorization|bearer|token|secret|password|api[_-]?key|signature)[\s:=]+[^,;\n]+`)

func (s *Server) renewCertificate(c model.Certificate) error {
	if e := s.issuer.Issue(&c); e != nil {
		_, err := s.store.DB.Exec(`UPDATE certificates SET last_error=? WHERE id=?`, renewalReason(c, e), c.ID)
		if err != nil {
			return err
		}
		return e
	}
	c.LastError = ""
	if e := s.store.UpdateCertificate(c); e != nil {
		return e
	}
	refs, e := s.store.ListNodesUsingCertificate(c.ID)
	if e == nil {
		go s.pushRefs(refs)
	}
	return e
}
func (s *Server) certificate(w http.ResponseWriter, r *http.Request) {
	s.certMu.Lock()
	defer s.certMu.Unlock()
	var c model.Certificate
	var e error
	raw := chi.URLParam(r, "id")
	if raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			fail(w, 400, "invalid certificate id")
			return
		}
		c, e = s.store.GetCertificate(id)
		if e != nil {
			result(w, nil, e)
			return
		}
	}
	if r.Method == "DELETE" {
		s.inboundMu.Lock()
		defer s.inboundMu.Unlock()
		c, e = s.store.GetCertificate(c.ID)
		if e != nil {
			result(w, nil, e)
			return
		}
		if c.InUseCount > 0 && r.URL.Query().Get("force") != "1" {
			fail(w, 409, "certificate in use")
			return
		}
		refs, e := s.store.ListNodesUsingCertificate(c.ID)
		if e == nil {
			e = s.store.DeleteCertificate(c.ID)
		}
		if e == nil {
			go s.pushRefs(refs)
		}
		result(w, ok, e)
		return
	}
	if strings.HasSuffix(r.URL.Path, "/renew") {
		if c.Provider == "manual" {
			fail(w, 400, "manual certificate requires new PEM")
			return
		}
		if e = s.renewCertificate(c); e != nil {
			fail(w, 502, "renewal failed")
			return
		}
		c, e = s.store.GetCertificate(c.ID)
		result(w, c, e)
		return
	}
	var in struct {
		Name, Domain, Provider *string
		SAN                    *[]string         `json:"san_domains"`
		Challenge              *string           `json:"acme_challenge"`
		Email                  *string           `json:"acme_email"`
		DNS                    map[string]string `json:"dns_config"`
		Auto                   *bool             `json:"auto_renew"`
		Cert                   *string           `json:"cert_pem"`
		Key                    *string           `json:"key_pem"`
	}
	if !body(w, r, &in) {
		return
	}
	if in.Cert != nil && strings.TrimSpace(*in.Cert) == "" {
		in.Cert = nil
	}
	if in.Key != nil && strings.TrimSpace(*in.Key) == "" {
		in.Key = nil
	}
	old := c
	for _, pair := range []struct{ dst, src *string }{{&c.Name, in.Name}, {&c.Domain, in.Domain}, {&c.Provider, in.Provider}, {&c.ACMEChallenge, in.Challenge}, {&c.ACMEEmail, in.Email}, {&c.CertPEM, in.Cert}, {&c.KeyPEM, in.Key}} {
		if pair.src != nil {
			*pair.dst = *pair.src
		}
	}
	if in.Auto != nil {
		c.AutoRenew = *in.Auto
	}
	if in.SAN != nil {
		c.SANDomains = *in.SAN
	}
	if len(in.DNS) > 0 {
		b, _ := json.Marshal(in.DNS)
		c.DNSConfigJSON = string(b)
	}
	if c.Name == "" || c.Domain == "" {
		fail(w, 400, "name and domain required")
		return
	}
	if c.Provider == "acme" && c.ACMEChallenge == "" {
		c.ACMEChallenge = "http-01"
	}
	issue := c.ID == 0 || in.Cert != nil || in.Key != nil || c.Domain != old.Domain || !slices.Equal(c.SANDomains, old.SANDomains) || c.Provider != old.Provider
	if issue {
		material := c
		if in.Cert != nil || in.Key != nil {
			material.Provider = "manual"
		}
		if e = s.issuer.Issue(&material); e != nil {
			fail(w, 400, "certificate issuance or validation failed")
			return
		}
		c.CertPEM, c.KeyPEM, c.NotAfter = material.CertPEM, material.KeyPEM, material.NotAfter
		c.LastError = ""
	}
	if c.ID == 0 {
		c, e = s.store.CreateCertificate(c)
		if e == nil {
			reply(w, 201, c)
			return
		}
	} else {
		e = s.store.UpdateCertificate(c)
		if e == nil && issue {
			var refs []db.NodeKernelRef
			refs, e = s.store.ListNodesUsingCertificate(c.ID)
			if e == nil {
				go s.pushRefs(refs)
			}
		}
		if e == nil {
			c, e = s.store.GetCertificate(c.ID)
		}
	}
	result(w, c, e)
}
