package singbox

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/nodahub/nodahub/internal/kernel/spec"
	"github.com/nodahub/nodahub/internal/model"
	"net"
	"strconv"
	"strings"
)

type Adapter struct{ spec.Base }

func New() Adapter { return Adapter{spec.Base{Kind: spec.TypeSingbox}} }

type obj = map[string]any

func (a Adapter) RenderServerConfig(ctx spec.RenderContext) ([]byte, error) {
	ins := []obj{}
	sniff := []string{}
	routing := ctx.RoutingConfig()
	sniffAll := routing.BlockBT || routing.Unlock != nil && routing.Unlock.Mode == "rules"
	for _, i := range ctx.Inbounds {
		if !i.Enabled || i.KernelType != a.Type() {
			continue
		}
		// An empty managed SS2022 user list would enable single-password mode:
		// clients already know the server key. Remove the listener instead.
		if i.Protocol == "shadowsocks" && ctx.Users != nil && len(ctx.Users[i.ID]) == 0 {
			continue
		}
		c, e := a.Parse(i)
		if e != nil {
			return nil, e
		}
		listen := i.Listen
		if listen == "" {
			listen = "0.0.0.0"
		}
		v := obj{"type": i.Protocol, "tag": fmt.Sprintf("in-%d", i.ID), "listen": listen, "listen_port": i.Port}
		users := []obj{}
		for _, u := range spec.Credentials(ctx, i, c) {
			o := obj{"name": model.KernelStatsName(u.ID, u.Username)}
			switch i.Protocol {
			case "vless", "vmess":
				o["uuid"] = u.UUID
				if c.Flow != "" {
					o["flow"] = c.Flow
				}
			case "tuic":
				o["uuid"] = u.UUID
				o["password"] = u.Password
			default:
				o["password"] = u.Password
			}
			users = append(users, o)
		}
		v["users"] = users
		switch i.Protocol {
		case "shadowsocks":
			if nets := a.PortNetworks(i); len(nets) == 1 {
				v["network"] = nets[0]
			}
			v["method"] = c.SSMethod
			v["password"] = c.ServerPassword
			if !strings.HasPrefix(c.SSMethod, "2022-blake3-aes-") || len(ctx.Users[i.ID]) == 0 {
				delete(v, "users")
			}
		case "anytls":
			if len(c.PaddingScheme) > 0 {
				v["padding_scheme"] = c.PaddingScheme
			}
		case "tuic":
			if c.TUICCongestion != "" {
				v["congestion_control"] = c.TUICCongestion
			}
		case "hysteria2":
			v["up_mbps"] = c.Hy2UpMbps
			v["down_mbps"] = c.Hy2DownMbps
			if c.Hy2ObfsPass != "" {
				v["obfs"] = obj{"type": "salamander", "password": c.Hy2ObfsPass}
			}
		}
		switch c.Transport {
		case "ws":
			t := obj{"type": "ws", "path": c.WSPath}
			if c.WSHost != "" {
				t["headers"] = obj{"Host": c.WSHost}
			}
			v["transport"] = t
		case "grpc":
			v["transport"] = obj{"type": "grpc", "service_name": c.GRPCServiceName}
		}
		if c.Security != "none" {
			tls := obj{"enabled": true, "server_name": c.SNI}
			if len(c.ALPN) > 0 {
				tls["alpn"] = c.ALPN
			}
			if c.Security == "reality" {
				if len(c.RealityServerNames) == 0 {
					return nil, fmt.Errorf("inbound %d: missing Reality server names", i.ID)
				}
				host, port, _ := net.SplitHostPort(c.RealityDest)
				n, e := strconv.Atoi(port)
				if e != nil {
					return nil, e
				}
				tls["server_name"] = c.RealityServerNames[0]
				shortIDs := c.RealityShortIDs
				if shortIDs == nil {
					shortIDs = []string{}
				}
				tls["reality"] = obj{"enabled": true, "private_key": c.RealityPrivateKey, "short_id": shortIDs, "handshake": obj{"server": host, "server_port": n}}
			} else {
				if i.CertID == nil {
					return nil, fmt.Errorf("inbound %d: TLS requires cert_id", i.ID)
				}
				base := fmt.Sprintf("certs/%d", *i.CertID)
				tls["certificate_path"] = base + ".crt"
				tls["key_path"] = base + ".key"
			}
			v["tls"] = tls
		}
		if e = spec.Merge(v, c.ExtraJSON); e != nil {
			return nil, e
		}
		if sniffAll || c.Sniff {
			sniff = append(sniff, v["tag"].(string))
		}
		ins = append(ins, v)
	}
	cfg := obj{"log": obj{"level": "info"}, "dns": obj{"servers": []obj{{"type": "local", "tag": "local"}}}, "inbounds": ins}
	out := []obj{{"type": "direct", "tag": "direct"}}
	route := obj{}
	var rules []obj
	if len(sniff) > 0 {
		rules = append(rules, obj{"inbound": sniff, "action": "sniff"})
	}
	sources, invert, err := ctx.SourceRejectRule(a.Type())
	if err != nil {
		return nil, err
	}
	if len(sources) > 0 {
		rule := obj{"source_ip_cidr": sources, "action": "reject"}
		if invert {
			rule["invert"] = true
		}
		rules = append(rules, rule)
	}
	if routing.BlockBT {
		rules = append(rules, obj{"protocol": "bittorrent", "action": "reject"})
	}
	if routing.BlockPrivate {
		rules = append(rules, obj{"ip_cidr": spec.PrivateCIDRs, "action": "reject"})
	}
	for _, relay := range ctx.Relays {
		inbounds := []string{fmt.Sprintf("in-%d", relay.EntryInboundID)}
		if relay.Reject || !spec.SupportsRelay(a.Type(), relay.Target.Protocol, relay.Target.Config.Transport) {
			rules = append(rules, obj{"inbound": inbounds, "action": "reject"})
			continue
		}
		tag := fmt.Sprintf("relay-%d", relay.RelayID)
		out = append(out, ClientOutbound(relay.Target, tag, relay.Insecure))
		rules = append(rules, obj{"inbound": inbounds, "outbound": tag})
	}
	if u := routing.Unlock; u != nil {
		if u.Type == "wireguard" {
			ep, err := wireguardEndpoint(u)
			if err != nil {
				return nil, err
			}
			cfg["endpoints"] = []obj{ep}
		} else {
			proxy, err := unlockOutbound(u)
			if err != nil {
				return nil, err
			}
			out = append(out, proxy)
		}
		switch u.Mode {
		case "rules":
			domains := spec.ResolveUnlockDomains(u)
			if len(domains) == 0 {
				return nil, errors.New("unlock rules mode requires at least one domain")
			}
			rules = append(rules, obj{"domain_suffix": domains, "outbound": "unlock"})
		case "all":
			route["final"] = "unlock"
		default:
			return nil, fmt.Errorf("unknown unlock mode %q", u.Mode)
		}
	}
	if len(rules) > 0 {
		route["rules"] = rules
	}
	if len(route) > 0 {
		cfg["route"] = route
	}
	cfg["outbounds"] = out
	return json.MarshalIndent(cfg, "", "  ")
}
