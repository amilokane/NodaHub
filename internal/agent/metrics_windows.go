//go:build windows

package agent

import (
	"golang.org/x/sys/windows"
	"unsafe"
)

var kernel32Metrics = windows.NewLazySystemDLL("kernel32.dll")
var getSystemTimes = kernel32Metrics.NewProc("GetSystemTimes")
var globalMemoryStatusEx = kernel32Metrics.NewProc("GlobalMemoryStatusEx")

func windowsCPUTimes() (total, idle uint64) {
	var idleTime, kernelTime, userTime windows.Filetime
	ok, _, _ := getSystemTimes.Call(uintptr(unsafe.Pointer(&idleTime)), uintptr(unsafe.Pointer(&kernelTime)), uintptr(unsafe.Pointer(&userTime)))
	if ok == 0 {
		return 0, 0
	}
	ticks := func(t windows.Filetime) uint64 { return uint64(t.HighDateTime)<<32 | uint64(t.LowDateTime) }
	return ticks(kernelTime) + ticks(userTime), ticks(idleTime)
}

func windowsMemory() (used, total uint64) {
	// MEMORYSTATUSEX, including the reserved final field expected by Windows.
	var m struct {
		Length, Load                                                                               uint32
		TotalPhysical, AvailablePhysical                                                           uint64
		TotalPageFile, AvailablePageFile, TotalVirtual, AvailableVirtual, AvailableExtendedVirtual uint64
	}
	m.Length = uint32(unsafe.Sizeof(m))
	ok, _, _ := globalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&m)))
	if ok == 0 || m.AvailablePhysical > m.TotalPhysical {
		return 0, 0
	}
	return m.TotalPhysical - m.AvailablePhysical, m.TotalPhysical
}

func diskSpace(dir string) (used, total uint64, err error) {
	path, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return 0, 0, err
	}
	var free uint64
	if err = windows.GetDiskFreeSpaceEx(path, nil, &total, &free); err != nil {
		return 0, 0, err
	}
	if total < free {
		return 0, 0, nil
	}
	return total - free, total, nil
}
