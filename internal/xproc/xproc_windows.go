//go:build windows

package xproc

import (
	"os/exec"
	"syscall"
)

const createNoWindow = 0x08000000

// Hide prevents Windows from allocating a visible console window for cmd.
// Required when the parent process is a GUI app (windowsgui subsystem):
// otherwise every console child (yt-dlp, curl, cmd) pops up a blank terminal.
func Hide(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CreationFlags |= createNoWindow
}
