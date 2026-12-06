//go:build !linux

package agent

import (
	"os"
	"os/exec"
)

func setChildProcAttr(*exec.Cmd) {}

func stopProcess(proc *os.Process, done <-chan struct{}) {
	_ = proc.Kill()
	<-done
}
