package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

// criticalNames are processes whose death logs you out, freezes the UI or panics the machine.
var criticalNames = map[string]bool{
	"launchd": true, "kernel_task": true, "WindowServer": true, "loginwindow": true,
	"Finder": true, "Dock": true, "SystemUIServer": true, "coreaudiod": true,
	"opendirectoryd": true, "securityd": true, "configd": true, "notifyd": true,
	"distnoted": true, "cfprefsd": true, "logd": true, "powerd": true, "mds": true,
	"fseventsd": true, "diskarbitrationd": true, "UserEventAgent": true,
}

func isCritical(p Proc) bool { return p.PID <= 1 || criticalNames[p.Name] }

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
