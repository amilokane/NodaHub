package kernel_test

import (
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/orbishub/orbishub/internal/kernel"
	"github.com/orbishub/orbishub/internal/kernel/spec"
)

func sourceRoutingContext(kind string, strict bool) spec.RenderContext {
	ctx := routingContext(kind)
	ctx.Node.Routing.BlockCNInbound = true
	ctx.Node.Routing.RelayWhitelistOnly = strict
	ctx.Node.Routing.AllowedSourceCIDRs = []string{"2400:3200::1/120"}
	ctx.AllowedSourceCIDRs = []string{"114.114.114.114"}
	return ctx
}

func TestSourceRejectRules(t *testing.T) {
	for _, kind := range []string{"singbox", "xray"} {
		for _, mode := range []string{"cn", "strict"} {
			t.Run(kind+"/"+mode, func(t *testing.T) {
				strict := mode == "strict"
				ctx := sourceRoutingContext(kind, strict)
				cfg := render(t, kind, ctx)
				baseline := render(t, kind, routingContext(kind))
				rules, previous, key := cfg.Route.Rules, baseline.Route.Rules, "source_ip_cidr"
				if kind == "xray" {
					rules, previous, key = cfg.Routing.Rules, baseline.Routing.Rules, "source"
					assertJSON(t, cfg.Outbounds[1], object{"protocol": "blackhole", "tag": "block"})
				}
				if len(rules) != len(previous)+1 {
					t.Fatalf("got %d rules, want %d", len(rules), len(previous)+1)
				}
				// Sing-box sniffs first. Both kernels check sources before
				// destination policies and relay routing.
				index := 0
				if kind == "singbox" {
					index = 1
				}
				assertJSON(t, rules[:index], previous[:index])
				assertJSON(t, rules[index+1:], previous[index:])
				rule := rules[index]
				invert := rule["invert"] == true
				if invert != (strict && kind == "singbox") ||
					kind == "singbox" && rule["action"] != "reject" ||
					kind == "xray" && (rule["outboundTag"] != "block" || rule["type"] != "field") {
					t.Fatal("incorrect source action or inversion")
				}
				var prefixes []netip.Prefix
				for _, cidr := range rule[key].([]any) {
					prefixes = append(prefixes, netip.MustParsePrefix(cidr.(string)))
				}
				for raw, blocked := range map[string]bool{
					"127.25.0.1": false, "::1": false,
					"114.114.114.114": false, "114.114.114.113": true, "114.114.114.115": true,
					"2400:3200::": false, "2400:3200::ff": false, "2400:3200::100": true,
					"8.8.8.8": strict, "2001:4860:4860::8888": strict,
				} {
					ip := netip.MustParseAddr(raw)
					matched := slices.ContainsFunc(prefixes, func(p netip.Prefix) bool { return p.Contains(ip) })
					if (matched != invert) != blocked {
						t.Errorf("source %s: rejected=%t, want %t", ip, matched != invert, blocked)
					}
				}
			})
		}
	}
}

func TestSourceRejectEmptyDifference(t *testing.T) {
	for _, kind := range []string{"singbox", "xray"} {
		ctx := sourceRoutingContext(kind, false)
		ctx.AllowedSourceCIDRs = []string{"0.0.0.0/0", "::/0"}
		cfg := render(t, kind, ctx)
		baseline := render(t, kind, routingContext(kind))
		assertJSON(t, cfg, baseline)
		if kind == "xray" {
			ctx.Node.Routing.RelayWhitelistOnly = true
			assertJSON(t, render(t, kind, ctx), baseline)
		}
	}
}

// Set ORBISHUB_TEST_SINGBOX / ORBISHUB_TEST_XRAY, or install the binaries on PATH.
func TestSourceRulesWithInstalledKernel(t *testing.T) {
	for kind, binary := range map[string]string{"singbox": "sing-box", "xray": "xray"} {
		t.Run(kind, func(t *testing.T) {
			path := os.Getenv("ORBISHUB_TEST_" + strings.ToUpper(kind))
			if path == "" {
				var err error
				if path, err = exec.LookPath(binary); err != nil {
					t.Skipf("%s not installed", binary)
				}
			}
			adapter, _ := kernel.Default.Get(kind)
			for _, mode := range []string{"cn", "strict"} {
				t.Run(mode, func(t *testing.T) {
					ctx := sourceRoutingContext(kind, mode == "strict")
					ctx.Relays[0].Target.Host = "192.0.2.4"
					ctx.Relays[0].Insecure = false
					data, err := adapter.RenderServerConfig(ctx)
					if err != nil {
						t.Fatal(err)
					}
					file := filepath.Join(t.TempDir(), "config.json")
					if err := os.WriteFile(file, data, 0600); err != nil {
						t.Fatal(err)
					}
					args := []string{"check", "-c", file}
					if kind == "xray" {
						args = []string{"run", "-test", "-config", file}
					}
					cmd := exec.CommandContext(t.Context(), path, args...)
					cmd.Dir = filepath.Dir(file)
					if out, err := cmd.CombinedOutput(); err != nil {
						t.Fatalf("config check: %v\n%s", err, out)
					}
				})
			}
		})
	}
}
