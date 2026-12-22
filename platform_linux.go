//go:build linux

package main

import "fmt"

// Strings and capabilities that differ per operating system.
const (
	osName          = "Linux"
	rescanMinSec    = 5 // shortest pause, in seconds, between background refreshes of the process list
	canCleanSwap    = true
	labelWired      = "kernel"
	labelCompressed = "zram"
	labelCompShort  = "zram"
	kernelPressure  = "memory pressure (PSI)"
	compressorName  = "zram size"
	swappedNote     = "(in swap or zram)"
	swapNote        = "Swap is shared by all processes. Killing a process frees its swapped pages at once; `swapoff -a && swapon -a`\n(key S, root) moves everything back into RAM and empties the swap area if there is enough free memory."
	wiredNote       = "slab, stacks and page tables the kernel cannot give back"
	compressedNote  = "RAM used by zram (compressed swap in memory)"
	purgeTitle      = "Drop caches?"
	purgeNote       = "Writes 3 to /proc/sys/vm/drop_caches: frees page cache, dentries and inodes. It does NOT empty swap, and needs root."
	emptySwapTitle  = "Empty swap (swapoff -a && swapon -a)?"
	emptySwapNote   = "Reads every swapped page back into RAM, then re-enables swap. Needs root and enough free RAM, and can stall the machine for a while."
)

// rootNotice explains what running without root hides.
func rootNotice(s Snapshot) string {
	return fmt.Sprintf("not root: %d of %d processes have no per-mapping breakdown (needs root); swap totals are still exact.", s.Skipped, s.Total)
}
