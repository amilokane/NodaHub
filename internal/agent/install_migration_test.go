package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/orbishub/orbishub/internal/agent/drivers"
)

type modernStatsDriver struct{ fakeDriver }

func (modernStatsDriver) Version(context.Context, string) (string, error) {
	return "sing-box version 1.14.7", nil
}

func TestMeteringMigration(t *testing.T) {
	t.Setenv("ORBISHUB_CHILD", "1")
	for _, test := range []string{"upgrade and downgrade", "failed launch", "real upgrade"} {
		t.Run(test, func(t *testing.T) {
			var driver KernelDriver = modernStatsDriver{}
			exe, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			if test == "real upgrade" {
				exe = os.Getenv("ORBISHUB_TEST_SINGBOX")
				if exe == "" {
					t.Skip("set ORBISHUB_TEST_SINGBOX to run the real upgrade")
				}
				driver = drivers.Singbox
				version, err := driver.Version(t.Context(), exe)
				if err != nil {
					t.Fatal(err)
				}
				if !hasNativeStats(version) {
					t.Skip("real upgrade needs a sing-box build with native stats")
				}
			}
			s := NewMultiKernelSupervisor(t.TempDir(), map[string]KernelDriver{"singbox": driver})
			defer s.Close()
			k := s.kernels["singbox"]
			stage := filepath.Join(filepath.Dir(k.bin), "stage")
			if err := os.MkdirAll(stage, 0700); err != nil {
				t.Fatal(err)
			}
			bin := filepath.Join(stage, driver.BinaryName())
			if test == "failed launch" {
				if err := os.WriteFile(bin, []byte("unlaunchable candidate"), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.Link(exe, k.bin); err != nil {
					t.Fatal(err)
				}
			} else {
				input, err := os.Open(exe)
				if err != nil {
					t.Fatal(err)
				}
				defer input.Close()
				output, err := os.OpenFile(bin, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
				if err != nil {
					t.Fatal(err)
				}
				_, err = io.Copy(output, input)
				closeErr := output.Close()
				if err != nil || closeErr != nil {
					t.Fatal(err, closeErr)
				}
			}
			original := []byte(`{"inbounds":[{"type":"vless","tag":"in-3","listen":"127.0.0.1","listen_port":0,"users":[{"name":"alice","uuid":"60715afd-b688-479f-aab4-96450624da03"}]}]}`)
			old, err := inject("singbox", original, "1.13.0", map[string]map[string]int64{"in-3": {"alice": 37}})
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(k.config(), old, 0600); err != nil {
				t.Fatal(err)
			}
			k.state.Version, k.state.ConfigHash = "1.13.0", "old-hash"
			err = k.installBinary(t.Context(), bin, 350*time.Millisecond)
			current, readErr := os.ReadFile(k.config())
			if readErr != nil {
				t.Fatal(readErr)
			}
			st := s.Status()["singbox"]
			if test == "failed launch" {
				if err == nil || !st.Running || st.Version != "1.13.0" || st.ConfigHash != "old-hash" || !bytes.Equal(current, old) {
					t.Fatalf("failed upgrade did not restore running installation: %+v, err=%v", st, err)
				}
				return
			}
			if err != nil || !st.Running || !hasNativeStats(st.Version) || st.ConfigHash != "" {
				t.Fatalf("upgrade failed: %+v, err=%v", st, err)
			}
			var next, previous statConfig
			if err := json.Unmarshal(old, &previous); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(current, &next); err != nil {
				t.Fatal(err)
			}
			address, secret, native := next.endpoint()
			if !native || !loopback(address) || secret == "" || next.Experimental.Stats.Listen != "" ||
				next.Experimental.Clash != previous.Experimental.Clash || !bytes.Contains(current, []byte("in-3:id:37")) {
				t.Fatal("replaced user label or left incorrect stats API")
			}
			if test == "upgrade and downgrade" {
				path, err := k.stageStatsMigration("1.13.0")
				if err != nil {
					t.Fatal(err)
				}
				raw, err := os.ReadFile(path)
				if err != nil || !bytes.Contains(raw, []byte(`"users":["in-3:id:37"]`)) || bytes.Contains(raw, []byte("orbishub-stats")) {
					t.Fatalf("legacy stats registration after downgrade: %v", err)
				}
			}
		})
	}
}
