package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/orbishub/orbishub/internal/agent/drivers"
	"github.com/orbishub/orbishub/internal/kernel"
	"github.com/orbishub/orbishub/internal/model"
	p "github.com/orbishub/orbishub/internal/protocol"
)

// Run with ORBISHUB_TEST_SINGBOX and ORBISHUB_TEST_XRAY pointing to real executables.
// The server, client and destination all use loopback.
func TestLiveKernelAccounting(t *testing.T) {
	clientBin := os.Getenv("ORBISHUB_TEST_SINGBOX")
	if clientBin == "" {
		t.Skip("set ORBISHUB_TEST_SINGBOX to run real kernel tests")
	}
	for _, kind := range []string{"singbox", "xray"} {
		t.Run(kind, func(t *testing.T) {
			bin := clientBin
			driver := drivers.Singbox
			if kind == "xray" {
				bin = os.Getenv("ORBISHUB_TEST_XRAY")
				if bin == "" {
					t.Skip("set ORBISHUB_TEST_XRAY")
				}
				driver = drivers.Xray
			}
			listenPort := func() int {
				t.Helper()
				l, err := net.Listen("tcp4", "127.0.0.1:0")
				if err != nil {
					t.Fatal(err)
				}
				port := l.Addr().(*net.TCPAddr).Port
				l.Close()
				return port
			}
			user := model.User{Username: "test-subscriber", UUID: "cc99bc39-82bb-4172-bfb9-68790f7fd7cd"}
			in := model.Inbound{ID: 7, Enabled: true, KernelType: kind, Protocol: "vless", ConfigJSON: "{}", Name: "loopback", Listen: "127.0.0.1", Port: listenPort()}
			a, _ := kernel.Default.Get(kind)
			raw, err := a.RenderServerConfig(kernel.RenderContext{Inbounds: []model.Inbound{in}, Users: map[int64][]model.User{in.ID: {user}}})
			if err != nil {
				t.Fatal(err)
			}
			if kind == "xray" {
				// Xray blocks loopback by default. Allow only the test destination.
				var cfg map[string]any
				if err := json.Unmarshal(raw, &cfg); err != nil {
					t.Fatal(err)
				}
				for _, value := range cfg["outbounds"].([]any) {
					out := value.(map[string]any)
					if out["protocol"] == "freedom" {
						out["settings"] = map[string]any{"finalRules": []any{map[string]any{"action": "allow", "ip": []string{"127.0.0.1/32"}}}}
					}
				}
				raw, err = json.Marshal(cfg)
				if err != nil {
					t.Fatal(err)
				}
			}
			s := NewMultiKernelSupervisor(t.TempDir(), map[string]KernelDriver{kind: driver})
			t.Cleanup(s.Close)
			k := s.kernels[kind]
			k.bin = bin
			k.state.Version, err = driver.Version(t.Context(), bin)
			if err != nil {
				t.Fatal(err)
			}
			if err = s.ApplyConfig(t.Context(), p.PushKernelConfigPayload{KernelType: kind, Config: raw, ConfigHash: "integration"}); err != nil {
				t.Fatal(err)
			}
			port := listenPort()
			clientCfg := fmt.Sprintf(`{"inbounds":[{"type":"mixed","listen":"127.0.0.1","listen_port":%d}],"outbounds":[{"type":"vless","server":"127.0.0.1","server_port":%d,"uuid":%q}]}`, port, in.Port, user.UUID)
			cfg := filepath.Join(t.TempDir(), "client.json")
			if !json.Valid([]byte(clientCfg)) {
				t.Fatal("invalid test client config")
			}
			if err = os.WriteFile(cfg, []byte(clientCfg), 0600); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			cmd := exec.CommandContext(ctx, clientBin, "run", "-c", cfg)
			if err = cmd.Start(); err != nil {
				cancel()
				t.Fatal(err)
			}
			t.Cleanup(func() { cancel(); cmd.Wait() })
			body := bytes.Repeat([]byte("payload"), 4096)
			dst := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write(body) }))
			defer dst.Close()
			proxyURL, _ := url.Parse(fmt.Sprintf("socks5://127.0.0.1:%d", port))
			client := http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL), DisableKeepAlives: true}, Timeout: 3 * time.Second}
			deadline := time.Now().Add(8 * time.Second)
			for {
				resp, err := client.Get(dst.URL)
				if err == nil {
					got, readErr := io.ReadAll(resp.Body)
					resp.Body.Close()
					if readErr == nil && bytes.Equal(got, body) {
						break
					}
				}
				if time.Now().After(deadline) {
					t.Fatalf("test proxy did not pass loopback traffic: %v; server %v", err, k.logs.tail(6))
				}
				time.Sleep(100 * time.Millisecond)
			}
			deadline = time.Now().Add(12 * time.Second)
			for {
				k.collector.mu.Lock()
				counter := pendingCount(&k.collector, key{tag: "in-7", user: user.Username})
				k.collector.mu.Unlock()
				if counter.Download >= int64(len(body)) {
					t.Logf("%s attributed %d download bytes to %s on in-7", k.state.Version, counter.Download, user.Username)
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("missing user and inbound attribution; last count %+v", counter)
				}
				time.Sleep(100 * time.Millisecond)
			}
		})
	}
}
