//go:build linux

package main

import "time"

// The Linux backend is the OS-independent code in procfs.go pointed at the real /proc and /sys.

func collectProcs(root bool) (procResult, error) { return collectProcsFS(realFS, root) }
func readSwapUsage() SwapUsage                   { return swapUsageFS(realFS) }
func readSwapFiles() []SwapFile                  { return swapFilesFS(realFS) }
func fullCommand(pid int) string                 { return fullCommandFS(realFS, pid) }
func samplePIDData(pid int) (PSample, bool)      { return samplePIDFS(realFS, pid) }

// sampleSys takes about one second: rates need two readings.
func sampleSys() Sys { return sampleSysFS(realFS, time.Second) }
