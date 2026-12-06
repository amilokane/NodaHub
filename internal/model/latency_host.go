package model

import (
	"net/netip"
	"regexp"
	"strings"
)

var dnsLabel = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`)
var numericHost = regexp.MustCompile(`(?i)^(0x[0-9a-f]+|[0-9]+)(\.(0x[0-9a-f]+|[0-9]+))*$`)

func ValidDomainSuffix(name string) bool {
	name = strings.TrimSuffix(name, ".")
	if len(name) == 0 || len(name) > 253 || numericHost.MatchString(name) {
		return false
	}
	for _, label := range strings.Split(name, ".") {
		if !dnsLabel.MatchString(label) {
			return false
		}
	}
	return true
}

// ValidLatencyHost checks the configured name or literal. The Agent also
// checks resolved addresses before using them.
func ValidLatencyHost(host string) bool {
	if ip, err := netip.ParseAddr(host); err == nil {
		if ip.Zone() != "" {
			return false
		}
		return !IsBlockedPublicAddr(ip)
	}
	lower := strings.ToLower(strings.TrimSuffix(host, "."))
	return lower != "localhost" && !strings.HasSuffix(lower, ".localhost") && !strings.HasSuffix(lower, ".local") && !strings.HasSuffix(lower, ".internal") && ValidDomainSuffix(host)
}
