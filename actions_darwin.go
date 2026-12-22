//go:build darwin

package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// freeCaches runs purge: it drops the disk cache. It does not empty swap, but frees
// reclaimable memory so less new data has to be pushed out.
func freeCaches() (string, error) {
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

// cleanSwap is not possible on macOS: the kernel manages its swap files.
func cleanSwap() (string, error) {
	return "", fmt.Errorf("macOS cannot empty swap: quit or kill the processes holding it")
}
