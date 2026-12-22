package main

import (
	"fmt"
	"os"
	"sort"
	"time"
)

// Cat is one footprint memory category of a process.
type Cat struct {
	Name    string
	Swapped int64
}

// Proc is one process and how much of its memory sits in swap/compressor.
type Proc struct {
	PID       int
	PPID      int
	App       string // application bundle (or executable) this process belongs to
	User      string
	Name      string
	Path      string // executable path on disk
	RSS       int64  // resident bytes
	Footprint int64  // physical footprint bytes
	Swapped   int64  // swapped or compressed bytes
	Cats      []Cat  // categories with swapped memory, largest first
}

// SwapUsage is the system swap total, from `sysctl vm.swapusage`.
type SwapUsage struct {
	Total, Used, Free int64
	Encrypted         bool
}

// SwapFile is one swap file on disk.
type SwapFile struct {
	Path string
	Size int64
}

// Snapshot is everything one scan finds.
type Snapshot struct {
	Procs   []Proc       // only processes with swapped memory > 0
	All     map[int]Proc // every process seen (for parent chains)
	Swap    SwapUsage
	Files   []SwapFile
	Skipped int // processes that could not be inspected (not root)
	Total   int // processes seen
	Root    bool
	At      time.Time
}

// procResult is what a platform's collectProcs returns.
type procResult struct {
	Procs   []Proc       // only processes with swapped memory > 0
	All     map[int]Proc // every process seen (for parent chains)
	Total   int          // processes seen
	Skipped int          // processes that could not be inspected
}

// scan takes one snapshot of the machine. Everything OS-specific lives in the
// platform files (scan_darwin.go, scan_linux.go, scan_other.go).
func scan() (Snapshot, error) {
	snap := Snapshot{Root: os.Geteuid() == 0, At: time.Now()}
	res, err := collectProcs(snap.Root)
	if err != nil {
		return snap, fmt.Errorf("%s: %w", osName, err)
	}
	snap.Procs, snap.All, snap.Total, snap.Skipped = res.Procs, res.All, res.Total, res.Skipped
	sort.Slice(snap.Procs, func(i, j int) bool { return snap.Procs[i].Swapped > snap.Procs[j].Swapped })
	snap.Swap = readSwapUsage()
	snap.Files = readSwapFiles()
	return snap, nil
}

func human(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}
