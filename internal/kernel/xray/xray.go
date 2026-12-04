package xray

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/nodahub/nodahub/internal/kernel/spec"
	"net"
	"strconv"
	"strings"
)

type Adapter struct{ spec.Base }

func New() Adapter { return Adapter{spec.Base{Kind: spec.TypeXray}} }

type obj = map[string]any

func (a Adapter) RenderServerConfig(ctx spec.RenderContext) ([]byte, error) {
	ins := []obj{}
	routing := ctx.RoutingConfig()
	sniffAll := routing.BlockBT || routing.Unlock != nil && routing.Unlock.Mode == "rules"
	for _, i := range ctx.Inbounds {
		if !i.Enabled || i.KernelType != a.Type() {
			continue
		}
		c, e := a.Parse(i)
		if e != nil {
			return nil, e
		}
		clients := []obj{}
		for _, u := range spec.Credentials(ctx, i, c) {
			o := obj{"email": u.Username}
			switch i.Protocol {
			case "vless", "vmess":
				o["id"] = u.UUID
				if c.Flow != "" {
					o["flow"] = c.Flow
				}
			default:
				o["password"] = u.Password
			}
			clients = append(clients, o)
		}
		settings := obj{"clients": clients}
		switch i.Protocol {
		case "vless":
			settings["decryption"] = "none"
		case "shadowsocks":
			settings["network"] = strings.Join(a.PortNetworks(i), ",")
			settings["method"] = c.SSMethod
			settings["password"] = c.ServerPassword
			if !strings.HasPrefix(c.SSMethod, "2022-blake3-aes-") || len(ctx.Users[i.ID]) == 0 {
				delete(settings, "clients")
			}
		}
		st := streamSettings(c)
		switch c.Security {
		case "tls":
			if i.CertID == nil {
				return nil, fmt.Errorf("inbound %d: TLS requires cert_id", i.ID)
			}
			base := fmt.Sprintf("certs/%d", *i.CertID)
			tls := obj{"serverName": c.SNI, "certificates": []obj{{"certificateFile": base + ".crt", "keyFile": base + ".key"}}}
			if len(c.ALPN) > 0 {
				tls["alpn"] = c.ALPN
			}
			st["tlsSettings"] = tls
		case "reality":
			if len(c.RealityServerNames) == 0 {
				return nil, fmt.Errorf("inbound %d: missing Reality server names", i.ID)
			}
			st["realitySettings"] = obj{"target": c.RealityDest, "serverNames": c.RealityServerNames, "privateKey": c.RealityPrivateKey, "shortIds": c.RealityShortIDs}
		}
		listen := i.Listen
		if listen == "" {
			listen = "0.0.0.0"
		}
		v := obj{"tag": fmt.Sprintf("in-%d", i.ID), "listen": listen, "port": i.Port, "protocol": i.Protocol, "settings": settings, "streamSettings": st, "sniffing": obj{"enabled": c.Sniff, "destOverride": []string{"http", "tls", "quic"}}}
		if e = spec.Merge(v, c.ExtraJSON); e != nil {
			return nil, e
		}
		if sniffAll {
			sniff, _ := v["sniffing"].(obj)
			if sniff == nil {
				sniff = obj{"destOverride": []string{"http", "tls", "quic"}}
				v["sniffing"] = sniff
			}
			sniff["enabled"] = true
		}
		ins = append(ins, v)
	}
	cfg := obj{"log": obj{"loglevel": "warning"}}
	out := []obj{{"protocol": "freedom", "tag": "direct"}, {"protocol": "blackhole", "tag": "block"}}
	rules := []obj{}
	if ctx.XrayAPIAddr != "" {
		host, port, e := net.SplitHostPort(ctx.XrayAPIAddr)
		n, err := strconv.Atoi(port)
		if e != nil || err != nil || !net.ParseIP(host).IsLoopback() || n < 1 || n > 65535 {
			return nil, errors.New("invalid xray API address")
		}
		ins = append(ins, obj{"listen": host, "port": n, "tag": "api-in", "protocol": "dokodemo-door", "settings": obj{"address": host}})
		cfg["stats"] = obj{}
		cfg["policy"] = obj{"levels": obj{"0": obj{"statsUserUplink": true, "statsUserDownlink": true}}, "system": obj{"statsInboundUplink": true, "statsInboundDownlink": true}}
		cfg["api"] = obj{"tag": "api", "services": []string{"StatsService"}}
		rules = append(rules, obj{"type": "field", "inboundTag": []string{"api-in"}, "outboundTag": "api"})
	}
	if routing.BlockBT {
		rules = append(rules, obj{"type": "field", "protocol": []string{"bittorrent"}, "outboundTag": "block"})
	}
	if routing.BlockPrivate {
		rules = append(rules, obj{"type": "field", "ip": spec.PrivateCIDRs, "outboundTag": "block"})
	}
	for _, relay := range ctx.Relays {
		if !spec.SupportsRelay(a.Type(), relay.Target.Protocol, relay.Target.Config.Transport) {
			return nil, fmt.Errorf("unsupported Xray relay target for relay %d", relay.RelayID)
		}
		tag := fmt.Sprintf("relay-%d", relay.RelayID)
		out = append(out, relayOutbound(relay.Target, tag, relay.Insecure))
		rules = append(rules, obj{"type": "field", "inboundTag": []string{fmt.Sprintf("in-%d", relay.EntryInboundID)}, "outboundTag": tag})
	}
	if u := routing.Unlock; u != nil {
		proxy, err := unlockOutbound(u)
		if err != nil {
			return nil, err
		}
		out = append(out, proxy)
		unlockRule := obj{"type": "field", "outboundTag": "unlock"}
		switch u.Mode {
		case "rules":
			domains := spec.ResolveUnlockDomains(u)
			for i := range domains {
				domains[i] = "domain:" + domains[i]
			}
			unlockRule["domain"] = domains
		case "all":
			unlockRule["network"] = "tcp,udp"
		default:
			return nil, fmt.Errorf("unknown unlock mode %q", u.Mode)
		}
		rules = append(rules, unlockRule)
	}
	cfg["routing"] = obj{"domainStrategy": "IPIfNonMatch", "rules": rules}
	cfg["outbounds"] = out
	cfg["inbounds"] = ins
	return json.MarshalIndent(cfg, "", "  ")
}
