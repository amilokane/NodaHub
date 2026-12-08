package xray

import (
	"fmt"

	"github.com/orbishub/orbishub/internal/kernel/spec"
	"github.com/orbishub/orbishub/internal/model"
)

func streamSettings(c spec.InboundConfig) obj {
	network := c.Transport
	if network == "" || network == "udp" {
		network = "tcp"
	}
	st := obj{"network": network}
	if c.Security != "" {
		st["security"] = c.Security
	}
	switch c.Transport {
	case "ws":
		st["wsSettings"] = obj{"path": c.WSPath, "host": c.WSHost}
	case "grpc":
		st["grpcSettings"] = obj{"serviceName": c.GRPCServiceName}
	case "xhttp":
		st["xhttpSettings"] = obj{"path": c.XHTTPPath, "host": c.XHTTPHost, "mode": c.XHTTPMode}
	}
	return st
}

func relayOutbound(ep spec.ProxyEndpoint, tag string, insecure bool) obj {
	c := ep.Config
	server := obj{"address": ep.Host, "port": ep.Port}
	settings := obj{}
	switch ep.Protocol {
	case "vless", "vmess":
		user := obj{"id": ep.UUID}
		if ep.Protocol == "vless" {
			user["encryption"] = "none"
			if c.Flow != "" {
				user["flow"] = c.Flow
			}
		} else {
			user["security"] = "auto"
		}
		server["users"] = []obj{user}
		settings["vnext"] = []obj{server}
	case "shadowsocks", "trojan":
		server["password"] = ep.Password
		if ep.Protocol == "shadowsocks" {
			server["method"] = c.SSMethod
		}
		settings["servers"] = []obj{server}
	}
	st := streamSettings(c)
	switch c.Security {
	case "tls":
		tls := obj{"serverName": ep.ServerName()}
		if insecure {
			tls["allowInsecure"] = true
		}
		if len(c.ALPN) > 0 {
			tls["alpn"] = c.ALPN
		}
		if c.Fingerprint != "" {
			tls["fingerprint"] = c.Fingerprint
		}
		st["tlsSettings"] = tls
	case "reality":
		fp := c.Fingerprint
		if fp == "" {
			fp = "chrome"
		}
		reality := obj{"publicKey": c.RealityPublicKey, "serverName": ep.ServerName(), "fingerprint": fp}
		if len(c.RealityShortIDs) > 0 {
			reality["shortId"] = c.RealityShortIDs[0]
		}
		st["realitySettings"] = reality
	}
	return obj{"tag": tag, "protocol": ep.Protocol, "settings": settings, "streamSettings": st}
}

func unlockOutbound(tag string, u *model.NodeUnlockConfig) (obj, error) {
	settings := obj{}
	protocol := u.Type
	switch u.Type {
	case "wireguard":
		mtu := u.WGMTU
		if mtu == 0 {
			mtu = 1280
		}
		settings = obj{
			"secretKey": u.WGPrivateKey, "address": u.WGLocalAddrs, "mtu": mtu,
			"peers": []obj{{"publicKey": u.WGPeerPubKey, "endpoint": u.WGEndpoint}},
		}
		if len(u.WGReserved) > 0 {
			settings["reserved"] = u.WGReserved
		}
	case "socks5", "http":
		if u.Type == "socks5" {
			protocol = "socks"
		}
		server := obj{"address": u.Server, "port": u.Port}
		if u.Username != "" || u.Password != "" {
			server["users"] = []obj{{"user": u.Username, "pass": u.Password}}
		}
		settings["servers"] = []obj{server}
	default:
		return nil, fmt.Errorf("unknown unlock type %q", u.Type)
	}
	return obj{"tag": tag, "protocol": protocol, "settings": settings}, nil
}
