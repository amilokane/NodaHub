//go:build !windows

package agent

func windowsCPUTimes() (uint64, uint64) { return 0, 0 }
func windowsMemory() (uint64, uint64)   { return 0, 0 }
