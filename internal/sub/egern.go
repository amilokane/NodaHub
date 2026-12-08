package sub

import "cmp"

// Egern represents a proxy as a single-key mapping, with the transport of
// VMess and VLESS nested separately from the protocol's own options.
func (e Endpoint) egernProxy() obj {
	c := e.Config
	p := obj{"name": e.Name, "server": e.Host, "port": e.Port}
	opt(p, "prev_hop", e.DialerProxy)
	tlsOptions := func(dst obj) {
		opt(dst, "sni", e.ServerName())
		if c.Security == "reality" {
			reality := obj{"public_key": c.RealityPublicKey}
			opt(reality, "short_id", first(c.RealityShortIDs))
			dst["reality"] = reality
		} else if e.Insecure {
			dst["skip_tls_verify"] = true
		}
	}
	switch e.Protocol {
	case "vmess", "vless":
		p["user_id"] = e.UUID
		if e.Protocol == "vmess" {
			p["security"] = "auto"
		} else {
			opt(p, "flow", c.Flow)
		}
		tr := obj{}
		var kind string
		switch c.Transport {
		case "", "tcp":
			if c.Security != "tls" && c.Security != "reality" {
				break
			}
			kind = "tls"
			tlsOptions(tr)
		case "ws":
			kind = "ws"
			tr["path"] = cmp.Or(c.WSPath, "/")
			if c.WSHost != "" {
				tr["headers"] = obj{"Host": c.WSHost}
			}
			if c.Security == "reality" {
				return nil
			}
			if c.Security == "tls" {
				kind = "wss"
				tlsOptions(tr)
			}
		case "grpc":
			if c.Security != "tls" && c.Security != "reality" {
				return nil
			}
			kind = "grpc"
			opt(tr, "service_name", c.GRPCServiceName)
			tlsOptions(tr)
		default:
			return nil
		}
		if kind != "" {
			p["transport"] = obj{kind: tr}
		}
	case "trojan":
		if c.Security == "none" {
			return nil
		}
		switch c.Transport {
		case "ws":
			ws := obj{"path": cmp.Or(c.WSPath, "/")}
			opt(ws, "host", c.WSHost)
			p["websocket"] = ws
		case "", "tcp":
		default:
			return nil
		}
		p["password"] = e.Password
		tlsOptions(p)
	case "shadowsocks":
		p["method"], p["password"] = c.SSMethod, e.Password
	case "hysteria2":
		p["auth"] = e.Password
		if c.Hy2ObfsPass != "" {
			p["obfs"], p["obfs_password"] = "salamander", c.Hy2ObfsPass
		}
		if c.Hy2UpMbps > 0 {
			p["bandwidth"] = c.Hy2UpMbps
		}
		if c.Hy2HopPorts != "" {
			p["ports"] = c.Hy2HopPorts
		}
		tlsOptions(p)
	case "tuic":
		p["uuid"], p["password"] = e.UUID, e.Password
		if len(c.ALPN) > 0 {
			p["alpn"] = c.ALPN
		}
		tlsOptions(p)
	case "anytls":
		p["password"] = e.Password
		tlsOptions(p)
	default:
		return nil
	}
	return obj{e.Protocol: p}
}
