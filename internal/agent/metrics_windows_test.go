//go:build windows

package agent

import "testing"

func TestWindowsHostMetrics(t *testing.T) {
	used, total := windowsMemory()
	allTicks, idle := windowsCPUTimes()
	if total == 0 || used == 0 || used > total || allTicks == 0 || idle > allTicks {
		t.Fatalf("invalid host metrics: memory %d/%d, idle ticks %d/%d", used, total, idle, allTicks)
	}
}
