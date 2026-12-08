package spec

import (
	"slices"
	"strings"

	"github.com/orbishub/orbishub/internal/model"
)

var RoutingPresets = map[string][]string{
	"ai": {
		"openai.com", "chatgpt.com", "oaistatic.com", "oaiusercontent.com",
		"anthropic.com", "claude.ai", "gemini.google.com", "generativelanguage.googleapis.com",
		"perplexity.ai", "copilot.microsoft.com", "x.ai", "grok.com",
	},
	"streaming": {
		"netflix.com", "nflxvideo.net", "nflximg.net", "disneyplus.com",
		"bamgrid.com", "hulu.com", "hbomax.com", "max.com", "primevideo.com",
		"tiktok.com", "tiktokv.com", "dazn.com", "bahamut.com.tw", "gamer.com.tw",
	},
}

var PrivateCIDRs = []string{
	"10.0.0.0/8", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12",
	"192.168.0.0/16", "100.64.0.0/10", "::1/128", "fc00::/7", "fe80::/10",
}

func ResolveDomains(raw []string) []string {
	var domains []string
	for _, d := range raw {
		d = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(d), "."))
		if d != "" {
			domains = append(domains, d)
		}
	}
	slices.Sort(domains)
	return slices.Compact(domains)
}

func ResolveUnlockDomains(u *model.NodeUnlockConfig) []string {
	if u == nil {
		return nil
	}
	var domains []string
	for _, p := range u.RulePresets {
		domains = append(domains, RoutingPresets[p]...)
	}
	for _, d := range u.CustomDomains {
		d = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(d), "."))
		if d != "" {
			domains = append(domains, d)
		}
	}
	slices.Sort(domains)
	return slices.Compact(domains)
}

// RoutingConfig excludes inactive unlock settings from the rendered config.
func (ctx RenderContext) RoutingConfig() model.NodeRouting {
	if ctx.Node.Routing == nil {
		return model.NodeRouting{}
	}
	r := *ctx.Node.Routing
	if r.Unlock != nil && !r.Unlock.Enabled {
		r.Unlock = nil
	}
	if len(r.ExtraUnlocks) > 0 {
		active := make([]model.NodeUnlockConfig, 0, len(r.ExtraUnlocks))
		for _, u := range r.ExtraUnlocks {
			if u.Enabled {
				active = append(active, u)
			}
		}
		r.ExtraUnlocks = active
	}
	return r
}

// SupportsRelay reports whether the entry kernel can dial this transport and protocol.
func SupportsRelay(kind, protocol, transport string) bool {
	if kind != TypeSingbox && kind != TypeXray {
		return false
	}
	for _, p := range (Base{Kind: kind}).Capabilities().Protocols {
		if protocol == p.Protocol {
			return transport == "" || slices.ContainsFunc(p.Transports, func(t TransportCap) bool {
				return t.Type == transport
			})
		}
	}
	return false
}
