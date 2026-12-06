package model

import (
	"fmt"
	"net/netip"
)

// ParseSourcePrefix accepts a network or a single host and normalizes both
// into prefixes suitable for matching addresses reported by the kernels.
func ParseSourcePrefix(raw string) (netip.Prefix, error) {
	if p, err := netip.ParsePrefix(raw); err == nil {
		if p.Addr().Is4In6() && p.Bits() >= 96 {
			p = netip.PrefixFrom(p.Addr().Unmap(), p.Bits()-96)
		}
		return p.Masked(), nil
	}
	if addr, err := netip.ParseAddr(raw); err == nil && addr.Zone() == "" {
		addr = addr.Unmap()
		return netip.PrefixFrom(addr, addr.BitLen()), nil
	}
	return netip.Prefix{}, fmt.Errorf("invalid allowed_source_cidrs address or prefix %q", raw)
}
