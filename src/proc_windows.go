//go:build windows

package main

import (
	"fmt"
	"os/exec"
	"syscall"
)

const processQueryLimitedInfo = 0x1000

// isProcessAlive checks whether a Windows process is still running via STILL_ACTIVE (259).
func isProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	h, err := syscall.OpenProcess(processQueryLimitedInfo, false, uint32(pid))
	if err != nil {
		return false
	}
	defer syscall.CloseHandle(h)
	var exitCode uint32
	if err := syscall.GetExitCodeProcess(h, &exitCode); err != nil {
		return false
	}
	return exitCode == 259 // STILL_ACTIVE (0x103)
}

// killProcessTree terminates a process and all its child processes on Windows.
func killProcessTree(pid int) error {
	if pid <= 0 {
		return fmt.Errorf("invalid pid: %d", pid)
	}
	cmd := exec.Command("taskkill", "/F", "/T", "/PID", fmt.Sprintf("%d", pid))
	return cmd.Run()
}

// configureCmdProcessGroup is a no-op on Windows because taskkill /T terminates the process tree.
func configureCmdProcessGroup(_ *exec.Cmd) {}
