package hub

import (
	"net/http/httptest"
	"testing"

	"github.com/nodahub/nodahub/internal/config"
)

func TestSubscriptionClientIP(t *testing.T) {
	for _, tc := range []struct {
		name, remote, real, want string
		forwarded                []string
		trusted                  bool
	}{
		{"direct-ipv6", "[2001:db8::1]:80", "192.0.2.1", "2001:db8::1", []string{"192.0.2.2"}, false},
		{"no-port", "2001:db8::1", "", "2001:db8::1", nil, false},
		{"invalid-forwarded", "127.0.0.1:80", "invalid", "127.0.0.1", []string{"unknown"}, true},
		{"real-ip", "127.0.0.1:80", "192.0.2.5", "192.0.2.5", nil, true},
		{"multiple-headers", "127.0.0.1:80", "192.0.2.5", "192.0.2.3", []string{" , unknown", "192.0.2.3, 192.0.2.1"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/", nil)
			r.RemoteAddr = tc.remote
			r.Header.Set("X-Real-IP", tc.real)
			for _, forwarded := range tc.forwarded {
				r.Header.Add("X-Forwarded-For", forwarded)
			}
			s := Server{cfg: config.HubConfig{TrustProxy: tc.trusted}}
			if got := s.subscriptionClientIP(r); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
