package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

// signalProc sends sig to pid and describes the outcome.
func signalProc(pid int, sig syscall.Signal) error {
	if pid <= 1 || pid == os.Getpid() {
		return fmt.Errorf("refusing to signal pid %d", pid)
	}
	return syscall.Kill(pid, sig)
}

// purge drops the disk cache (`purge`). It does not empty swap, but frees
// reclaimable memory so less new data has to be pushed out.
func purge() (string, error) {
	var cmd *exec.Cmd
	if os.Geteuid() == 0 {
		cmd = exec.Command("purge")
	} else {
		cmd = exec.Command("sudo", "-n", "purge")
	}
	out, err := cmd.CombinedOutput()
	msg := strings.TrimSpace(string(out))
	if err != nil {
		if msg == "" {
			msg = err.Error()
		}
		return msg, fmt.Errorf("purge needs root (run swap-master with sudo): %s", msg)
	}
	return "disk cache purged", nil
}
