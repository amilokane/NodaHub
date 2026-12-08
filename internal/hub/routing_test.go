package hub

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/orbishub/orbishub/internal/model"
)

func TestValidateNodeRouting(t *testing.T) {
	key := base64.StdEncoding.EncodeToString(make([]byte, 32))
	socks := model.NodeUnlockConfig{Enabled: true, Type: "socks5", Mode: "rules", Server: "127.0.0.1", Port: 1080, RulePresets: []string{"ai", "streaming"}}
	wg := model.NodeUnlockConfig{Enabled: true, Type: "wireguard", Mode: "all", WGPrivateKey: key, WGPeerPubKey: key, WGEndpoint: "[2001:db8::1]:65535", WGLocalAddrs: []string{"172.16.0.2/32", "fd00::1/128"}, WGReserved: []int{0, 1, 255}}
	for _, tc := range []struct {
		name  string
		base  model.NodeUnlockConfig
		edit  func(*model.NodeUnlockConfig)
		valid bool
	}{
		{"disabled incomplete", model.NodeUnlockConfig{}, nil, true},
		{"both presets", socks, nil, true},
		{"HTTP custom suffix", socks, func(u *model.NodeUnlockConfig) {
			u.Type = "http"
			u.Server = "proxy.example."
			u.RulePresets = nil
			u.CustomDomains = []string{"A.Example."}
		}, true},
		{"IPv6", socks, func(u *model.NodeUnlockConfig) { u.Server = "::1"; u.Port = 1 }, true},
		{"bad type", socks, func(u *model.NodeUnlockConfig) { u.Type = "socks4" }, false},
		{"bad mode", socks, func(u *model.NodeUnlockConfig) { u.Mode = "" }, false},
		{"empty suffixes", socks, func(u *model.NodeUnlockConfig) { u.RulePresets = nil }, false},
		{"unknown preset", socks, func(u *model.NodeUnlockConfig) { u.RulePresets = []string{"unknown"} }, false},
		{"wildcard", socks, func(u *model.NodeUnlockConfig) { u.CustomDomains = []string{"*.example.net"} }, false},
		{"IP suffix", socks, func(u *model.NodeUnlockConfig) { u.CustomDomains = []string{"1.2.3.4"} }, false},
		{"too many domains", socks, func(u *model.NodeUnlockConfig) { u.CustomDomains = make([]string, 201) }, false},
		{"zero port", socks, func(u *model.NodeUnlockConfig) { u.Port = 0 }, false},
		{"high port", socks, func(u *model.NodeUnlockConfig) { u.Port = 65536 }, false},
		{"WireGuard defaults", wg, nil, true},
		{"WireGuard min MTU", wg, func(u *model.NodeUnlockConfig) { u.WGMTU = 576; u.WGReserved = nil }, true},
		{"WireGuard max MTU", wg, func(u *model.NodeUnlockConfig) { u.WGMTU = 65535; u.WGEndpoint = "exit.test:1" }, true},
		{"short key", wg, func(u *model.NodeUnlockConfig) { u.WGPrivateKey = key[:8] }, false},
		{"bad public key", wg, func(u *model.NodeUnlockConfig) { u.WGPeerPubKey = "!" + key[1:] }, false},
		{"raw key", wg, func(u *model.NodeUnlockConfig) { u.WGPeerPubKey = strings.TrimSuffix(key, "=") }, false},
		{"key newline", wg, func(u *model.NodeUnlockConfig) { u.WGPrivateKey += "\n" }, false},
		{"missing port", wg, func(u *model.NodeUnlockConfig) { u.WGEndpoint = "example.org" }, false},
		{"endpoint zero port", wg, func(u *model.NodeUnlockConfig) { u.WGEndpoint = "example.org:0" }, false},
		{"endpoint high port", wg, func(u *model.NodeUnlockConfig) { u.WGEndpoint = "example.org:65536" }, false},
		{"endpoint whitespace", wg, func(u *model.NodeUnlockConfig) { u.WGEndpoint = " example.org:80" }, false},
		{"no local address", wg, func(u *model.NodeUnlockConfig) { u.WGLocalAddrs = nil }, false},
		{"bad local address", wg, func(u *model.NodeUnlockConfig) { u.WGLocalAddrs = []string{"1.1.1.1"} }, false},
		{"reserved length", wg, func(u *model.NodeUnlockConfig) { u.WGReserved = []int{1} }, false},
		{"reserved negative", wg, func(u *model.NodeUnlockConfig) { u.WGReserved = []int{-1, 0, 0} }, false},
		{"reserved overflow", wg, func(u *model.NodeUnlockConfig) { u.WGReserved = []int{0, 256, 0} }, false},
		{"MTU low", wg, func(u *model.NodeUnlockConfig) { u.WGMTU = 575 }, false},
		{"MTU high", wg, func(u *model.NodeUnlockConfig) { u.WGMTU = 65536 }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u := tc.base
			if tc.edit != nil {
				tc.edit(&u)
			}
			if err := validateRouting(&model.NodeRouting{Unlock: &u}); (err == nil) != tc.valid {
				t.Fatalf("valid=%v, error=%v", tc.valid, err)
			}
		})
	}
	for _, host := range []string{"", "x\ny", "proxy name", "https://proxy", ".bad", "a..b", "a-.test", strings.Repeat("a", 64) + ".test", "256.2.3.4"} {
		if validProxyHost(host) {
			t.Errorf("accepted invalid host %q", host)
		}
	}
}
