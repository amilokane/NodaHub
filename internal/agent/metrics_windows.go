//go:build windows

package agent

import "golang.org/x/sys/windows"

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
