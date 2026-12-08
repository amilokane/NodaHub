package hub

import (
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/orbishub/orbishub/internal/config"
)

func TestSubscriptionClientIP(t *testing.T) {
	for _, tc := range []struct {
		name, remote, real, want string
		forwarded                []string
		trusted                  bool
		proxies                  []netip.Prefix
	}{
		{"direct-ipv6", "[2001:db8::1]:80", "192.0.2.1", "2001:db8::1", []string{"192.0.2.2"}, false, nil},
		{"no-port", "2001:db8::1", "", "2001:db8::1", nil, false, nil},
		{"invalid-forwarded", "127.0.0.1:80", "invalid", "127.0.0.1", []string{"unknown"}, true, nil},
		{"real-ip", "127.0.0.1:80", "192.0.2.5", "192.0.2.5", nil, true, nil},
		{"rightmost-prevents-left-spoofing", "127.0.0.1:80", "192.0.2.5", "192.0.2.1", []string{"198.51.100.9, unknown", "192.0.2.3, 192.0.2.1"}, true, nil},
		{"trusted-proxy-chain", "10.0.0.2:443", "192.0.2.5", "192.0.2.3", []string{"198.51.100.9, 192.0.2.3, 10.0.0.1"}, true, []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}},
		{"untrusted-peer-ignores-headers", "198.51.100.5:443", "192.0.2.5", "198.51.100.5", []string{"192.0.2.1"}, true, []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/", nil)
			r.RemoteAddr = tc.remote
			r.Header.Set("X-Real-IP", tc.real)
			for _, forwarded := range tc.forwarded {
				r.Header.Add("X-Forwarded-For", forwarded)
			}
			s := Server{
				cfg: config.HubConfig{TrustProxy: tc.trusted, TrustedProxies: tc.proxies},
			}
			if got := s.subscriptionClientIP(r); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
