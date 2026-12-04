//go:build aix || darwin || dragonfly || freebsd || linux

package agent

import "syscall"

func diskSpace(dir string) (used, total uint64, err error) {
	var fs syscall.Statfs_t
	if err = syscall.Statfs(dir, &fs); err != nil {
		return 0, 0, err
	}
	if fs.Bsize <= 0 || fs.Blocks < fs.Bfree || fs.Bfree < 0 {
		return 0, 0, nil
	}
	blockSize := uint64(fs.Bsize)
	return uint64(fs.Blocks-fs.Bfree) * blockSize, uint64(fs.Blocks) * blockSize, nil
}
