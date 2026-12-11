//go:build !windows

package main

import (
	"fmt"
	"os/exec"
	"syscall"
)

// isProcessAlive checks whether a Unix process exists via signal 0.
func isProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}

// killProcessTree terminates the child process group (fallback to single PID) on Unix.
func killProcessTree(pid int) error {
	if pid <= 0 {
		return fmt.Errorf("invalid pid: %d", pid)
	}
	if err := syscall.Kill(-pid, syscall.SIGKILL); err != nil {
		return syscall.Kill(pid, syscall.SIGKILL)
	}
	return nil
}

// configureCmdProcessGroup places the child into its own process group so killProcessTree can clean up children.
func configureCmdProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}
