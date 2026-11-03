//go:build !windows

package report

import "os/exec"

func prepareBrowser(cmd *exec.Cmd) {}
