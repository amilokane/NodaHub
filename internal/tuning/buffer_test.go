package tuning

import (
	"fmt"
	"net/netip"
	"testing"
)

func TestBufferEvidenceNeedsStableActiveFlow(t *testing.T) {
	local := map[netip.Addr]bool{netip.MustParseAddr("192.0.2.1"): true}
	snapshot := func(rate string, acknowledged int, flags string) map[string]deliverySample {
		line := fmt.Sprintf("0 0 192.0.2.1:443 203.0.113.1:12001 cubic rtt:40/2 bytes_acked:%d delivery_rate %s %s", acknowledged, rate, flags)
		return deliverySamples([]byte(line), local)
	}
	a := snapshot("100Mbps", 10000, "")
	b := snapshot("105Mbps", 20000, "")
	c := snapshot("106Mbps", 30000, "")
	for _, tc := range []struct {
		name    string
		samples []map[string]deliverySample
		ok      bool
	}{
		{"active", []map[string]deliverySample{a, b, c}, true},
		{"idle", []map[string]deliverySample{a, a, a}, false},
		{"unstable", []map[string]deliverySample{a, b, snapshot("150Mbps", 30000, "")}, false},
		{"app limited", []map[string]deliverySample{a, b, snapshot("106Mbps", 30000, "app_limited")}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, ok := stableDelivery(tc.samples)
			if ok != tc.ok {
				t.Fatalf("accepted=%v", ok)
			}
		})
	}
}

func TestBufferPlanPreservesDefaultsAndExistingLargerLimits(t *testing.T) {
	values := map[string]string{
		"net.core.rmem_max": "67108864", "net.core.wmem_max": "212992",
		"net.ipv4.tcp_rmem": "4096 131072 4194304", "net.ipv4.tcp_wmem": "4096 16384 4194304",
	}
	ch, _ := bufferPlan(512<<20, values, deliverySample{bps: 1e9, rttMs: 100})
	if len(ch) != 3 || ch[0].After != "16777216" || ch[1].After != "4096 131072 16777216" || ch[2].After != "4096 16384 16777216" {
		t.Fatalf("unexpected memory cap or defaults: %+v", ch)
	}
	ch, _ = bufferPlan(512<<20, values, deliverySample{})
	if len(ch) != 0 {
		t.Fatal("changed buffers without evidence")
	}
}
