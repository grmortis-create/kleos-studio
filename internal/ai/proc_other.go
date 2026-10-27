//go:build !windows

package ai

import (
	"os"
	"os/exec"
	"syscall"
)

// hideAndGroup puts the child in its own process group so the whole tree can
// be killed at once.
func hideAndGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// killTree kills the child's process group (our own child only).
func killTree(p *os.Process) error {
	if p == nil {
		return nil
	}
	if err := syscall.Kill(-p.Pid, syscall.SIGKILL); err != nil {
		return p.Kill()
	}
	return nil
}
