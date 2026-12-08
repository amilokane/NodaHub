package hub

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/orbishub/orbishub/internal/model"
)

type routeClassifier struct {
	lookupTXT func(context.Context, string) ([]string, error)
	mu        sync.Mutex
	origins   map[netip.Addr]string
	expires   time.Time
}

func newRouteClassifier(lookupTXT func(context.Context, string) ([]string, error)) *routeClassifier {
	if lookupTXT == nil {
		lookupTXT = net.DefaultResolver.LookupTXT
	}
	return &routeClassifier{lookupTXT: lookupTXT, origins: make(map[netip.Addr]string)}
}

// Team Cymru expects reverse-order octets for IPv4 and reverse-order nibbles for IPv6.
func originQueryName(addr netip.Addr) string {
	if addr.Is4() {
		b := addr.As4()
		return fmt.Sprintf("%d.%d.%d.%d.origin.asn.cymru.com.", b[3], b[2], b[1], b[0])
	}
	const hex = "0123456789abcdef"
	var name strings.Builder
	octets := addr.As16()
	for i := len(octets) - 1; i >= 0; i-- {
		b := octets[i]
		name.WriteByte(hex[b&15])
		name.WriteByte('.')
		name.WriteByte(hex[b>>4])
		name.WriteByte('.')
	}
	name.WriteString("origin6.asn.cymru.com.")
	return name.String()
}

func (c *routeClassifier) originASN(ctx context.Context, addr netip.Addr) string {
	c.mu.Lock()
	if now := time.Now(); !now.Before(c.expires) {
		clear(c.origins)
		c.expires = now.Add(24 * time.Hour)
	}
	asn, ok := c.origins[addr]
	c.mu.Unlock()
	if ok {
		return asn
	}

	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	txt, err := c.lookupTXT(ctx, originQueryName(addr))
	if err != nil {
		return "" // Retry transient resolver failures on the next trace.
	}
	for _, record := range txt {
		first, _, found := strings.Cut(record, "|")
		if fields := strings.Fields(first); found && len(fields) > 0 {
			asn = fields[0]
			break
		}
	}
	c.mu.Lock()
	c.origins[addr] = asn
	c.mu.Unlock()
	return asn
}

var routePrefixes = []struct {
	prefix netip.Prefix
	net    string
}{
	{netip.MustParsePrefix("59.43.0.0/16"), "CN2"},
	{netip.MustParsePrefix("202.97.0.0/16"), "163"},
	{netip.MustParsePrefix("219.158.0.0/16"), "4837"},
	{netip.MustParsePrefix("218.105.0.0/16"), "9929"},
	{netip.MustParsePrefix("210.51.0.0/16"), "9929"},
	{netip.MustParsePrefix("223.118.0.0/15"), "CMI"},
	{netip.MustParsePrefix("223.120.0.0/15"), "CMI"},
}

func (c *routeClassifier) hopNet(ctx context.Context, ip string) string {
	addr, err := netip.ParseAddr(ip)
	if err != nil || addr.Zone() != "" {
		return ""
	}
	addr = addr.Unmap()
	if addr.Is4() {
		for _, b := range routePrefixes {
			if !b.prefix.Contains(addr) {
				continue
			}
			if b.net == "CMI" && c.originASN(ctx, addr) == "58807" {
				return "CMIN2"
			}
			return b.net
		}
		return ""
	}
	if !addr.IsGlobalUnicast() || addr.IsPrivate() {
		return ""
	}
	switch c.originASN(ctx, addr) {
	case "4809":
		return "CN2"
	case "4134":
		return "CT"
	case "9929":
		return "9929"
	case "4837":
		return "4837"
	case "58453":
		return "CMI"
	case "58807":
		return "CMIN2"
	}
	return ""
}

// DNS waits for separate hops can overlap while the slice retains TTL order.
func (c *routeClassifier) annotate(ctx context.Context, hops []model.RouteHop) {
	var wg sync.WaitGroup
	limit := make(chan struct{}, 4)
	for i := range hops {
		select {
		case limit <- struct{}{}:
		case <-ctx.Done():
			wg.Wait()
			return
		}
		wg.Go(func() {
			defer func() { <-limit }()
			hops[i].Net = c.hopNet(ctx, hops[i].IP)
		})
	}
	wg.Wait()
}

func classifyRoute(hops []model.RouteHop) string {
	seen := make(map[string]bool)
	ctBeforeCN2 := false
	for _, h := range hops {
		if h.Net == "CT" && !seen["CN2"] {
			ctBeforeCN2 = true
		}
		seen[h.Net] = true
	}
	switch {
	case seen["CN2"] && !seen["163"] && !ctBeforeCN2:
		return "电信 CN2 GIA"
	case seen["CN2"]:
		return "电信 CN2 GT"
	case seen["163"] || seen["CT"]:
		return "电信 163"
	case seen["9929"]:
		return "联通 9929"
	case seen["4837"]:
		return "联通 4837"
	case seen["CMIN2"]:
		return "移动 CMIN2"
	case seen["CMI"]:
		return "移动 CMI"
	default:
		return "未识别"
	}
}
