//go:build !aix && !darwin && !dragonfly && !freebsd && !linux && !windows

package agent

func diskSpace(string) (used, total uint64, err error) {
	return 0, 0, nil
}
