package agent

import (
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/orbishub/orbishub/internal/config"
	p "github.com/orbishub/orbishub/internal/protocol"
	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
	"golang.org/x/net/ipv6"
)

func TestTraceAddress(t *testing.T) {
	v4 := netip.MustParseAddr("192.0.2.7")
	v6 := netip.MustParseAddr("2001:db8::7")
	addrs := []netip.Addr{v6, netip.MustParseAddr("192.0.2.2"), v4}
	for _, tc := range []struct {
		name   string
		family int
		addrs  []netip.Addr
		noV4   bool
		noV6   bool
		want   netip.Addr
		err    string
	}{
		{name: "prefer routable IPv4", addrs: addrs, want: v4},
		{name: "IPv6 fallback", addrs: addrs, noV4: true, want: v6},
		{name: "force IPv6", family: 6, addrs: addrs, want: v6},
		{name: "force IPv4", family: 4, addrs: addrs, want: v4},
		{name: "missing AAAA", family: 6, addrs: []netip.Addr{v4}, err: p.TraceNoIPv6Address},
		{name: "no IPv6 route", family: 6, addrs: addrs, noV6: true, err: p.TraceNoIPv6Route},
		{name: "mapped IPv4", addrs: []netip.Addr{netip.MustParseAddr("::ffff:192.0.2.7")}, want: v4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ip, err := traceAddress(tc.addrs, tc.family, func(ip netip.Addr) bool {
				return ip == v4 && !tc.noV4 || ip == v6 && !tc.noV6
			})
			if tc.err != "" {
				if err == nil || err.Error() != tc.err {
					t.Fatalf("error = %v, want %q", err, tc.err)
				}
			} else if err != nil || ip != tc.want {
				t.Fatalf("got %v, %v; want %v", ip, err, tc.want)
			}
		})
	}
	for _, local := range []string{"127.100.0.1", "::ffff:127.0.0.5", "::", "::1", "0.0.0.0"} {
		_, err := traceAddress([]netip.Addr{v4, netip.MustParseAddr(local)}, 0, func(netip.Addr) bool {
			t.Fatal("routability checked before rejecting local DNS answer")
			return true
		})
		if err == nil {
			t.Errorf("accepted %s", local)
		}
	}
}

func TestTraceValidation(t *testing.T) {
	for _, raw := range []string{
		"{", `{"host":"::1"}`, `{"host":"localhost."}`, `{"host":"[::1]:4"}`,
		`{"host":"01.2.3.4"}`, `{"host":"0x7f000001"}`, `{"host":"a..b"}`,
		`{"host":"example.org","family":7}`, `{"host":"example.org","max_hops":-1}`,
		`{"host":"example.org","max_hops":31}`,
	} {
		if ack := handleTrace(t.Context(), json.RawMessage(raw)); ack.OK || ack.Error == "" {
			t.Errorf("invalid request %s: %+v", raw, ack)
		}
	}
	ack := handleTrace(t.Context(), json.RawMessage(`{"host":"192.0.2.7","family":6}`))
	if ack.OK || ack.Host != "192.0.2.7" || ack.Error != p.TraceNoIPv6Address {
		t.Fatal(ack)
	}
}

func TestMatchTraceReply(t *testing.T) {
	const id, seq = 1234, 37
	marker := []byte("orbishub-trace-test")
	for _, host := range []string{"192.0.2.7", "2001:db8::7"} {
		t.Run(host, func(t *testing.T) {
			dst := netip.MustParseAddr(host)
			router := dst.Next()
			var request, reply, exceeded, unreachable icmp.Type = ipv4.ICMPTypeEcho, ipv4.ICMPTypeEchoReply, ipv4.ICMPTypeTimeExceeded, ipv4.ICMPTypeDestinationUnreachable
			header := make([]byte, 24) // Include IPv4 options in the quote.
			protoOffset, dstOffset := 9, 16
			header[0], header[9] = 0x46, icmpV4Protocol
			if dst.Is6() {
				request, reply, exceeded, unreachable = ipv6.ICMPTypeEchoRequest, ipv6.ICMPTypeEchoReply, ipv6.ICMPTypeTimeExceeded, ipv6.ICMPTypeDestinationUnreachable
				header = make([]byte, 40)
				protoOffset, dstOffset = 6, 24
				header[0], header[6] = 0x60, icmpV6Protocol
			}
			copy(header[dstOffset:], dst.AsSlice())
			marshal := func(typ icmp.Type, code int, body icmp.MessageBody) []byte {
				t.Helper()
				m := icmp.Message{Type: typ, Code: code, Body: body}
				b, err := m.Marshal(nil)
				if err != nil {
					t.Fatal(err)
				}
				return b
			}
			echo := &icmp.Echo{ID: id, Seq: seq, Data: marker}
			quoted := append(header, marshal(request, 0, echo)[:8]...)
			timeExceeded := func(data []byte) []byte { return marshal(exceeded, 0, &icmp.TimeExceeded{Data: data}) }
			check := func(b []byte, peer netip.Addr, wantOK, wantReached bool) {
				t.Helper()
				s, reached, ok := matchTraceReply(b, dst, peer, id, marker)
				if ok != wantOK || reached != wantReached || ok && s != seq {
					t.Fatalf("seq=%d reached=%t ok=%t; packet %x", s, reached, ok, b)
				}
			}
			check(marshal(reply, 0, echo), dst, true, true)
			check(marshal(reply, 0, echo), router, false, false)
			check(marshal(request, 0, echo), dst, false, false)
			check(marshal(reply, 0, &icmp.Echo{ID: id + 1, Seq: seq, Data: marker}), dst, false, false)
			check(marshal(reply, 0, &icmp.Echo{ID: id, Seq: seq}), dst, false, false)
			check(timeExceeded(quoted), router, true, false)
			check(marshal(exceeded, 1, &icmp.TimeExceeded{Data: quoted}), router, false, false)
			check(marshal(unreachable, 0, &icmp.DstUnreach{Data: quoted}), router, false, false)
			for _, offset := range []int{0, protoOffset, dstOffset, len(header), len(header) + 4} {
				malformed := append([]byte(nil), quoted...)
				malformed[offset] ^= 0xff
				check(timeExceeded(malformed), router, false, false)
			}
			for i := range len(quoted) {
				check(timeExceeded(quoted[:i]), router, false, false)
			}
			if dst.Is4() {
				binary.BigEndian.PutUint16(quoted[6:8], 1) // A non-first fragment.
				check(timeExceeded(quoted), router, false, false)
			}
		})
	}
}

func TestTraceCommandDispatch(t *testing.T) {
	serverConn := make(chan *websocket.Conn, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		up := websocket.Upgrader{}
		if conn, err := up.Upgrade(w, r, nil); err == nil {
			serverConn <- conn
		}
	}))
	defer server.Close()
	agentConn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	client := Client{Config: config.AgentConfig{HeartbeatInterval: time.Hour}}
	done := make(chan struct{})
	go func() {
		defer close(done)
		client.session(t.Context(), agentConn, time.Now(), nil)
	}()
	hub := <-serverConn
	defer func() { hub.Close(); <-done }()
	hub.SetReadDeadline(time.Now().Add(5 * time.Second))
	read := func(typ, id string, ack any) {
		t.Helper()
		var env p.Envelope
		if err := hub.ReadJSON(&env); err != nil || env.Type != typ || env.RequestID != id {
			t.Fatalf("received %v, %v", env, err)
		}
		if err := json.Unmarshal(env.Payload, ack); err != nil {
			t.Fatal(err)
		}
	}
	write := func(typ, id string, payload any) {
		t.Helper()
		env, err := p.NewEnvelope(typ, id, payload)
		if err != nil {
			t.Fatal(err)
		}
		if err := hub.WriteJSON(env); err != nil {
			t.Fatal(err)
		}
	}
	var hello p.HelloPayload
	read(p.Hello, "", &hello)
	if !hello.SupportsTrace {
		t.Fatal("missing trace capability")
	}
	// Occupy the four slots without opening privileged sockets.
	func() {
		for range maxConcurrentTraces {
			traceSlots <- struct{}{}
			defer func() { <-traceSlots }()
		}
		write(p.TraceRoute, "full", p.TraceRoutePayload{Host: "192.0.2.1"})
		var ack p.TraceRouteAckPayload
		read(p.TraceRouteAck, "full", &ack)
		if ack.OK || !strings.Contains(ack.Error, "busy") {
			t.Fatal(ack)
		}
		write(p.Ping, "ping", p.PingPayload{})
		read(p.Pong, "ping", &p.PongPayload{})
	}()
	write(p.TraceRoute, "test", p.TraceRoutePayload{Host: "192.0.2.1", Family: 6})
	var ack p.TraceRouteAckPayload
	read(p.TraceRouteAck, "test", &ack)
	if ack.Host != "192.0.2.1" || ack.OK || ack.Error != p.TraceNoIPv6Address {
		t.Fatal(ack)
	}
}

func TestTraceResultOutOfOrder(t *testing.T) {
	start := time.Now()
	r := traceResult{
		hops: []p.TraceRouteHop{{TTL: 1}, {TTL: 2}, {TTL: 3}},
		// Sequences 1..3 are round one, 4..6 are round two.
		sent: []time.Time{{}, start, start, start, start.Add(time.Second), {}, {}},
	}
	dst := netip.MustParseAddr("192.0.2.2")
	router := netip.MustParseAddr("192.0.2.1")
	for _, seq := range []int{-1, 0, 7, 5, 4} {
		if r.record(traceReply{seq: seq, ip: dst, at: start, reached: true}) || r.reachedAt != 0 {
			t.Fatalf("accepted unsent or stale sequence %d", seq)
		}
	}
	if r.record(traceReply{seq: 3, ip: dst, at: start.Add(time.Millisecond), reached: true}) ||
		r.record(traceReply{seq: 2, ip: dst, at: start.Add(2 * time.Millisecond), reached: true}) {
		t.Fatal("first hop is still missing")
	}
	if r.reachedAt != 2 || r.hops[0].IP != "" {
		t.Fatalf("out-of-order destination replies: %+v", r)
	}
	if !r.record(traceReply{seq: 4, ip: router, at: start.Add(time.Second + 3500*time.Microsecond)}) {
		t.Fatal("second round did not fill missing hop")
	}
	if hop := r.hops[0]; hop.IP != router.String() || hop.TTL != 1 || hop.RttMs != 3.5 {
		t.Fatalf("wrong hop or timestamp for second round: %+v", hop)
	}
}

func TestTraceResultSilentAndPartial(t *testing.T) {
	start := time.Now()
	result := traceResult{
		hops: []p.TraceRouteHop{{TTL: 1}, {TTL: 2}, {TTL: 3}},
		sent: []time.Time{{}, start, start, start},
	}
	if hops, reached, err := result.path(); err == nil || err.Error() != p.TraceNoRouterReplies || reached || len(hops) != 0 {
		t.Fatalf("silent path = %+v, %v, %v", hops, reached, err)
	}
	router := netip.MustParseAddr("192.0.2.9")
	result.record(traceReply{seq: 2, ip: router, at: start.Add(time.Millisecond)})
	if hops, reached, err := result.path(); err != nil || reached || len(hops) != 2 || hops[1].IP != router.String() {
		t.Fatalf("partial path = %+v, %v, %v", hops, reached, err)
	}
}
