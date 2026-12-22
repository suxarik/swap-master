//go:build darwin

package main

import "fmt"

// Strings and capabilities that differ per operating system.
const (
	osName          = "macOS"
	rescanMinSec    = 45 // shortest pause, in seconds, between background refreshes of the process list
	canCleanSwap    = false
	labelWired      = "wired"
	labelCompressed = "compressed"
	labelCompShort  = "comp"
	kernelPressure  = "kernel memory pressure"
	compressorName  = "compressor size"
	swappedNote     = "(swapped out or held in the memory compressor)"
	swapNote        = "macOS keeps swap in shared files, not per process: they live in the swapfile* files above and cannot be\nattributed to one file. Killing the process frees its pages at once; the OS shrinks the files later."
	wiredNote       = "pinned by the kernel, can never be swapped"
	compressedNote  = "RAM holding compressed pages (cheaper than swap)"
	purgeTitle      = "Run `purge`?"
	purgeNote       = "Drops the disk cache. It does NOT empty swap, and needs root."
	emptySwapTitle  = ""
	emptySwapNote   = ""
)

// rootNotice explains what running without root hides.
func rootNotice(s Snapshot) string {
	return fmt.Sprintf("not root: %d of %d processes (other users') cannot be inspected. Run with sudo for everything.", s.Skipped, s.Total)
}
