package agent

import (
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	p "github.com/orbishub/orbishub/internal/protocol"
)

func TestSameConfigCrashRecoveryAndDurableStop(t *testing.T) {
	t.Setenv("ORBISHUB_CHILD", "1")
	s := NewMultiKernelSupervisor(t.TempDir(), map[string]KernelDriver{"fake": fakeDriver{}})
	defer s.Close()
	s.Observe = 50 * time.Millisecond
	k := s.kernels["fake"]
	k.bin, _ = os.Executable()
	cfg := p.PushKernelConfigPayload{KernelType: "fake", ConfigHash: "known", Config: json.RawMessage(`"valid"`)}
	if err := s.ApplyConfig(t.Context(), cfg); err != nil {
		t.Fatal(err)
	}
	before := k.proc
	if err := s.ApplyConfig(t.Context(), cfg); err != nil || k.proc != before {
		t.Fatal("identical configuration replaced process", err)
	}
	if err := before.cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(4 * time.Second)
	for {
		k.mu.Lock()
		restarted := k.proc != before
		k.mu.Unlock()
		if restarted {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("kernel was not restarted")
		}
		time.Sleep(10 * time.Millisecond)
	}
	ack, err := s.Handle(t.Context(), p.Envelope{Type: p.StopNode, RequestID: "stop"})
	if err != nil || ack.Type != p.CommandAck || k.proc != nil {
		t.Fatal("stop not confirmed", err, ack)
	}
	if _, err := os.Stat(k.config()); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("kernel would resume on Agent restart", err)
	}
	if err := s.ApplyConfig(t.Context(), cfg); err != nil || !s.Status()["fake"].Running {
		t.Fatal("re-enable failed", err)
	}
}
