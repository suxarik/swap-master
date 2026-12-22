package main

import (
	"fmt"
	"os"
	"syscall"
)

// signalProc sends sig to pid. It refuses pid 0/1 and itself.
func signalProc(pid int, sig syscall.Signal) error {
	if pid <= 1 || pid == os.Getpid() {
		return fmt.Errorf("refusing to signal pid %d", pid)
	}
	p, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return p.Signal(sig)
}
