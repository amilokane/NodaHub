package config

import (
	"strings"
	"testing"
)

func TestLoadHubTrustedProxies(t *testing.T) {
	args := []string{"--data-dir", t.TempDir(), "--trust-proxy", "true", "--jwt-secret", strings.Repeat("s", 32), "--trusted-proxies"}
	for _, raw := range []string{"invalid", "127.0.0.1,invalid", ",", "192.0.2.1/36"} {
		if _, err := LoadHub(append(args, raw)); err == nil || !strings.Contains(err.Error(), "trusted_proxies") {
			t.Errorf("unexpected result for %q: %v", raw, err)
		}
	}
	c, err := LoadHub(append(args, "127.0.0.1, ::1/128, 10.0.0.0/8"))
	if err != nil || len(c.TrustedProxies) != 3 {
		t.Fatal(c.TrustedProxies, err)
	}
}
