//go:build !darwin && !linux

package main

import "fmt"

// Unsupported platforms compile (so `go build` works everywhere) but report an error
// when scanning. See scan_linux.go and scan_darwin.go for the real backends.

const (
	osName          = "this OS"
	canCleanSwap    = false
	labelWired      = "wired"
	labelCompressed = "compressed"
	labelCompShort  = "comp"
	kernelPressure  = "memory pressure"
	compressorName  = "compressor size"
	swappedNote     = ""
	swapNote        = ""
	wiredNote       = ""
	compressedNote  = ""
	purgeTitle      = ""
	purgeNote       = ""
	emptySwapTitle  = ""
	emptySwapNote   = ""
)

var critical = map[string]string{}
var important = map[string]string{}
var systemPrefixes = []string{}

func rootNotice(s Snapshot) string { return "" }

func collectProcs(root bool) (procResult, error) {
	return procResult{}, fmt.Errorf("unsupported operating system: swap-master supports macOS and Linux")
}
func readSwapUsage() SwapUsage              { return SwapUsage{} }
func readSwapFiles() []SwapFile             { return nil }
func fullCommand(pid int) string            { return "" }
func samplePIDData(pid int) (PSample, bool) { return PSample{}, false }
func sampleSys() Sys                        { return Sys{} }
func freeCaches() (string, error)           { return "", fmt.Errorf("not supported on this OS") }
func cleanSwap() (string, error)            { return "", fmt.Errorf("not supported on this OS") }
