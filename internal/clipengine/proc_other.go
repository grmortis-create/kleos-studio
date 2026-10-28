//go:build !windows

package clipengine

import (
	"os/exec"
	"syscall"
)

// procGroup: the engine runs in its own process group, so Stop also ends
// the clip worker and ffmpeg.
type procGroup struct{ pgid int }

func prepareCmd(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func attach(cmd *exec.Cmd) (*procGroup, error) {
	return &procGroup{pgid: cmd.Process.Pid}, nil
}

func (g *procGroup) kill(cmd *exec.Cmd) {
	if g != nil && g.pgid > 0 {
		_ = syscall.Kill(-g.pgid, syscall.SIGKILL)
		return
	}
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}
