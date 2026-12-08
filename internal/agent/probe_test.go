package agent

import (
	"context"
	"net"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	p "github.com/orbishub/orbishub/internal/protocol"
)

func TestProbeLatencyTCP(t *testing.T) {
	listen := func(name string) (net.Listener, p.ProbeTarget) {
		t.Helper()
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { l.Close() })
		addr := l.Addr().(*net.TCPAddr)
		return l, p.ProbeTarget{Name: name, Host: addr.IP.String(), Port: addr.Port}
	}
	listener, open := listen("open")
	stopped, closed := listen("closed")
	stopped.Close()

	// Count the actual connections made with the default attempt count.
	accepted := make(chan error, 1)
	go func() {
		for range 4 {
			conn, err := listener.Accept()
			if err != nil {
				accepted <- err
				return
			}
			conn.Close()
		}
		accepted <- nil
	}()
	start := time.Now()
	ack := probeLatency(t.Context(), p.ProbeLatencyPayload{Targets: []p.ProbeTarget{open, closed}, TimeoutMs: 500}, true)
	if !ack.OK || len(ack.Points) != 2 || ack.UpdatedAt < start.Unix() {
		t.Fatalf("unexpected ack %+v", ack)
	}
	select {
	case err := <-accepted:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("listener did not receive four connections")
	}
	if got := ack.Points[0]; got.Name != open.Name || !got.OK || got.LossPct != 0 || got.Error != "" || got.LatencyMs < 0 || got.LatencyMs > time.Since(start).Milliseconds()+1 {
		t.Fatalf("open port %+v", got)
	}
	if got := ack.Points[1]; got.Name != closed.Name || got.OK || got.LossPct != 100 || got.LatencyMs != 0 || got.Error == "" {
		t.Fatalf("closed port %+v", got)
	}
}

func TestProbeCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	got := probeLatency(ctx, p.ProbeLatencyPayload{Targets: []p.ProbeTarget{{Name: "unused"}}}, false)
	if got.OK || got.Error == "" || len(got.Points) != 0 {
		t.Fatalf("canceled probe %+v", got)
	}
}

func TestProbeHostnameAddress(t *testing.T) {
	for _, addr := range []string{
		"127.0.0.3:443", "[::ffff:127.0.0.2]:443", "[::]:443", "[::1]:443",
		"169.254.169.254:80", "10.0.0.1:443", "192.168.1.1:443", "172.16.0.5:443", "100.64.0.1:443", "[fe80::1]:443",
	} {
		if err := checkProbeAddress("tcp", addr, nil); err == nil {
			t.Errorf("accepted local/private address %q", addr)
		}
	}
	if err := checkProbeAddress("tcp", "192.0.2.3:443", nil); err != nil {
		t.Fatal(err)
	}
}

func TestDiskUsage(t *testing.T) {
	dir := t.TempDir()
	for _, p := range []string{dir, filepath.Join(dir, "not-created", "yet")} {
		h := (&sampler{}).sample(p)
		if h.DiskUsed > h.DiskTotal {
			t.Fatalf("invalid disk stats used=%d total=%d", h.DiskUsed, h.DiskTotal)
		}
		switch runtime.GOOS {
		case "linux", "windows", "darwin", "ios", "android", "freebsd", "dragonfly", "aix":
			if h.DiskTotal == 0 {
				t.Fatalf("missing total disk size for %q", p)
			}
		}
	}
	if used, total := diskUsage("\x00"); used != 0 || total != 0 {
		t.Fatalf("invalid path returned used=%d total=%d", used, total)
	}
}
