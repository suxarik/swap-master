//go:build linux

package main

import "time"

// The Linux backend is the OS-independent code in procfs.go pointed at the real /proc and /sys.

func collectProcs(root bool, _ scanOpts, emit func(scanEvent)) error {
	res, err := collectProcsFS(realFS, root)
	if err != nil {
		return err
	}
	// reading /proc is fast, so everything arrives at once
	emit(scanEvent{All: res.All})
	measured := make([]Proc, 0, len(res.All))
	for _, p := range res.All {
		measured = append(measured, p)
	}
	emit(scanEvent{Measured: measured, Done: len(measured), Total: len(measured), Skipped: res.Skipped})
	return nil
}

func readSwapUsage() SwapUsage              { return swapUsageFS(realFS) }
func readSwapFiles() []SwapFile             { return swapFilesFS(realFS) }
func fullCommand(pid int) string            { return fullCommandFS(realFS, pid) }
func samplePIDData(pid int) (PSample, bool) { return samplePIDFS(realFS, pid) }

// sampleSys takes about one second: rates need two readings.
func sampleSys() Sys { return sampleSysFS(realFS, time.Second) }
