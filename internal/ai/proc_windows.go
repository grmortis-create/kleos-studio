//go:build windows

package ai

import (
	"os"
	"os/exec"
	"strconv"
	"syscall"
)

const (
	createNoWindow        = 0x08000000
	createNewProcessGroup = 0x00000200
)

// hideAndGroup makes the child windowless (no console flash) and the root of
// its own process group.
func hideAndGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow | createNewProcessGroup,
	}
}

// killTree kills the process and all of its descendants (npm shims start
// node, which starts the real CLI). It targets our own PID only - never a
// process name.
func killTree(p *os.Process) error {
	if p == nil {
		return nil
	}
	tk := exec.Command(taskkillPath(), "/T", "/F", "/PID", strconv.Itoa(p.Pid))
	hideAndGroup(tk)
	if err := tk.Run(); err != nil {
		// The tree may already be gone; make sure the root dies.
		_ = p.Kill()
	}
	return nil
}

func taskkillPath() string {
	if root := os.Getenv("SystemRoot"); root != "" {
		return root + `\System32\taskkill.exe`
	}
	return "taskkill.exe"
}
