package hub

import (
	"encoding/base64"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/nodahub/nodahub/internal/kernel/spec"
	"github.com/nodahub/nodahub/internal/model"
)

// Hosts are administrator-configured literals. DNS resolution during a sync
// could stall configuration delivery or silently expand a trusted source.
func publicRelayIP(host string) netip.Addr {
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		host = host[1 : len(host)-1]
	}
	ip, err := netip.ParseAddr(host)
	ip = ip.Unmap()
	if err != nil || ip.Zone() != "" || !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return netip.Addr{}
	}
	return ip
}

func (s *Server) allowedSourceCIDRs(n model.Node) ([]string, error) {
	hosts, err := s.store.RelaySourceHosts(n.ID)
	if err != nil {
		return nil, err
	}
	allowed := []string{"127.0.0.0/8", "::1/128"}
	allowed = append(allowed, n.Routing.AllowedSourceCIDRs...)
	for _, host := range hosts {
		if ip := publicRelayIP(host); ip.IsValid() {
			allowed = append(allowed, netip.PrefixFrom(ip, ip.BitLen()).String())
		}
	}
	slices.Sort(allowed)
	return slices.Compact(allowed), nil
}

func validProxyHost(host string) bool {
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.Zone() == "" || model.ValidDomainSuffix(host)
}

func validateWireGuard(u *model.NodeUnlockConfig) error {
	for _, key := range []string{u.WGPrivateKey, u.WGPeerPubKey} {
		b, err := base64.StdEncoding.Strict().DecodeString(key)
		if err != nil || len(b) != 32 || base64.StdEncoding.EncodeToString(b) != key {
			return errors.New("WireGuard keys must be standard Base64 encodings of 32 bytes")
		}
	}
	host, port, err := net.SplitHostPort(u.WGEndpoint)
	n, portErr := strconv.ParseUint(port, 10, 16)
	if err != nil || !validProxyHost(host) || portErr != nil || n == 0 {
		return errors.New("invalid WireGuard endpoint host or port")
	}
	if len(u.WGLocalAddrs) == 0 {
		return errors.New("provide at least one WireGuard local CIDR")
	}
	for _, addr := range u.WGLocalAddrs {
		if _, err := netip.ParsePrefix(addr); err != nil {
			return errors.New("invalid WireGuard local CIDR")
		}
	}
	if len(u.WGReserved) != 0 && len(u.WGReserved) != 3 {
		return errors.New("WireGuard reserved must be empty or contain three bytes")
	}
	for _, b := range u.WGReserved {
		if b < 0 || b > 255 {
			return errors.New("WireGuard reserved bytes must be in 0..255")
		}
	}
	if u.WGMTU != 0 && (u.WGMTU < 576 || u.WGMTU > 65535) {
		return errors.New("WireGuard MTU must be zero or in 576..65535")
	}
	return nil
}

func validateRouting(r *model.NodeRouting) error {
	if err := r.ValidateAllowedSources(); err != nil {
		return err
	}
	if r == nil || r.Unlock == nil || !r.Unlock.Enabled {
		return nil
	}
	u := r.Unlock
	switch u.Type {
	case "socks5", "http":
		if !validProxyHost(u.Server) || u.Port < 1 || u.Port > 65535 {
			return errors.New("invalid unlock server host or port")
		}
	case "wireguard":
		if err := validateWireGuard(u); err != nil {
			return err
		}
	default:
		return errors.New("unknown unlock type")
	}
	switch u.Mode {
	case "all":
		return nil
	case "rules":
		for _, preset := range u.RulePresets {
			if _, ok := spec.RoutingPresets[preset]; !ok {
				return errors.New("unknown unlock rule preset")
			}
		}
		if len(u.CustomDomains) > 200 {
			return errors.New("at most 200 custom domain suffixes are allowed")
		}
		for _, domain := range u.CustomDomains {
			if !model.ValidDomainSuffix(domain) {
				return errors.New("invalid custom domain suffix")
			}
		}
		if len(spec.ResolveUnlockDomains(u)) == 0 {
			return errors.New("rules mode requires at least one domain")
		}
	default:
		return errors.New("unknown unlock mode")
	}
	return nil
}

func (s *Server) nodeRouting(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	var routing *model.NodeRouting
	if !body(w, r, &routing) {
		return
	}
	if err := validateRouting(routing); err != nil {
		fail(w, 400, err.Error())
		return
	}
	s.gate.Lock()
	defer s.gate.Unlock()
	ins, err := s.store.ListInboundsByNode(id)
	if err != nil {
		result(w, nil, err)
		return
	}
	if err := s.store.SetNodeRouting(id, routing); err != nil {
		result(w, nil, err)
		return
	}
	node, err := s.store.GetNode(id)
	if err != nil {
		result(w, nil, err)
		return
	}
	s.WS.merge(&node)
	kinds := make(map[string]bool)
	for _, k := range node.Kernels {
		if k.Installed {
			kinds[k.KernelType] = true
		}
	}
	for _, in := range ins {
		if in.Enabled {
			kinds[in.KernelType] = true
		}
	}
	for _, kind := range []string{spec.TypeSingbox, spec.TypeXray} {
		if kinds[kind] {
			go s.backgroundSync(id, kind)
		}
	}
	reply(w, 200, node)
}
