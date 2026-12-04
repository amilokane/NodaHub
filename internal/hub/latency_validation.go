package hub

import (
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/nodahub/nodahub/internal/model"
)

var dnsLabel = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`)
var numericHost = regexp.MustCompile(`(?i)^(0x[0-9a-f]+|[0-9]+)(\.(0x[0-9a-f]+|[0-9]+))*$`)

func validLatencyHost(host string) bool {
	if ip, err := netip.ParseAddr(host); err == nil {
		if ip.Zone() != "" {
			return false
		}
		ip = ip.Unmap()
		return !ip.IsLoopback() && !ip.IsUnspecified()
	}
	// A trailing dot identifies an absolute DNS name.
	host = strings.TrimSuffix(host, ".")
	lower := strings.ToLower(host)
	if len(host) == 0 || len(host) > 253 || lower == "localhost" || strings.HasSuffix(lower, ".localhost") || numericHost.MatchString(host) {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if !dnsLabel.MatchString(label) {
			return false
		}
	}
	return true
}

func validateLatencyTargets(targets []model.LatencyTarget) error {
	if len(targets) > 30 {
		return errors.New("at most 30 latency targets are allowed")
	}
	names := make(map[string]bool, len(targets))
	for _, pt := range targets {
		if strings.TrimSpace(pt.Name) == "" || utf8.RuneCountInString(pt.Name) > 20 || names[pt.Name] {
			return errors.New("latency target names must be unique and 1 to 20 characters long")
		}
		if !validLatencyHost(pt.Host) || pt.Port < 1 || pt.Port > 65535 {
			return fmt.Errorf("invalid latency target host or port for %q", pt.Name)
		}
		names[pt.Name] = true
	}
	return nil
}
