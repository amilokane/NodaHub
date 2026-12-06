//go:build linux

package agent

import (
	"os"
	"os/exec"
	"syscall"
	"time"
)

func setChildProcAttr(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
}

func stopProcess(proc *os.Process, done <-chan struct{}) {
	_ = proc.Signal(syscall.SIGTERM)
	select {
	case <-done:
		return
	case <-time.After(3 * time.Second):
	}
	_ = proc.Kill()
	<-done
}
