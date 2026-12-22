//go:build linux

package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

// freeCaches drops the page cache, dentries and inodes. It does not empty swap.
func freeCaches() (string, error) {
	if os.Geteuid() != 0 {
		return "", fmt.Errorf("dropping caches needs root (run swap-master with sudo)")
	}
	syscall.Sync()
	if err := os.WriteFile("/proc/sys/vm/drop_caches", []byte("3\n"), 0); err != nil {
		return "", err
	}
	return "page cache, dentries and inodes dropped", nil
}

// cleanSwap moves every swapped page back into RAM and re-enables swap. It refuses
// when free RAM could not hold the swapped data, because swapoff would then trigger
// the OOM killer.
func cleanSwap() (string, error) {
	if os.Geteuid() != 0 {
		return "", fmt.Errorf("emptying swap needs root (run swap-master with sudo)")
	}
	if err := swapOffCheck(parseKV(readFile("/proc/meminfo"))); err != nil {
		return "", err
	}
	if out, err := exec.Command("swapoff", "-a").CombinedOutput(); err != nil {
		return "", fmt.Errorf("swapoff -a failed: %s", strings.TrimSpace(string(out)))
	}
	if out, err := exec.Command("swapon", "-a").CombinedOutput(); err != nil {
		return "", fmt.Errorf("swap is OFF and swapon -a failed: %s", strings.TrimSpace(string(out)))
	}
	return "swap emptied and re-enabled", nil
}
