//go:build windows

package syncstorage

import (
	"os/exec"
	"syscall"
)

func detachProcess(cmd *exec.Cmd) {
	// CREATE_NEW_PROCESS_GROUP | DETACHED_PROCESS — Work X outlives the test process.
	const detached = 0x00000008 | 0x00000200
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: detached,
		HideWindow:    true,
	}
}
