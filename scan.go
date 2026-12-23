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
	Pending   bool   // listed, but not measured yet in the scan that is still running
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

// scanEvent is one step of a scan. A scan streams events so the list can be drawn
// at once and filled in as measurements arrive, instead of blocking until every
// process has been measured (which on a loaded machine takes a long time).
type scanEvent struct {
	All      map[int]Proc // the whole process table, nothing measured yet (sent first)
	Measured []Proc       // processes whose swap was measured; authoritative for those PIDs
	Done     int          // how many processes have been measured so far
	Total    int          // how many will be measured
	Skipped  int          // processes that cannot be inspected (not root)
	Swap     *SwapUsage   // swap totals (sent once, early)
	Files    []SwapFile
	Final    bool // the scan is over
	Err      error
}

// scanOpts tunes one scan.
type scanOpts struct {
	// Light asks for a small refresh: re-measure only the PIDs in Only, at low priority,
	// and keep everything else as it was. Platforms where a full scan is cheap ignore it.
	Light bool
	Only  map[int]bool
}

// collect is the platform's collector; tests replace it. It calls emit for the
// process table first, then for batches of measured processes, biggest first.
var collect = collectProcs

// startScan runs a scan in the background and streams its events.
func startScan(o scanOpts) <-chan scanEvent {
	ch := make(chan scanEvent, 32)
	go func() {
		defer close(ch)
		u := readSwapUsage()
		ch <- scanEvent{Swap: &u, Files: readSwapFiles()}
		err := collect(os.Geteuid() == 0, o, func(ev scanEvent) { ch <- ev })
		ch <- scanEvent{Final: true, Err: err}
	}()
	return ch
}

// scanAcc accumulates events into a picture of the machine. While a scan runs the
// picture lists every process (unmeasured ones marked Pending, with the value of
// the previous scan if there was one); when it ends only real swap holders remain.
type scanAcc struct {
	all                  map[int]Proc
	prev                 map[int]Proc
	total, done, skipped int
	swap                 SwapUsage
	files                []SwapFile
	light                bool         // a small refresh: unmeasured holders keep their old values
	fresh                map[int]bool // PIDs measured in this scan
	listed               bool         // the process table has arrived
	haveSwap             bool         // the swap totals have arrived
}

func newAcc(prev []Proc) *scanAcc {
	a := &scanAcc{prev: map[int]Proc{}, all: map[int]Proc{}, fresh: map[int]bool{}}
	for _, p := range prev {
		a.prev[p.PID] = p
	}
	return a
}

func (a *scanAcc) apply(ev scanEvent) {
	if ev.Swap != nil {
		a.swap, a.haveSwap = *ev.Swap, true
	}
	if ev.Files != nil {
		a.files = ev.Files
	}
	if ev.All != nil {
		a.listed = true
		a.all = make(map[int]Proc, len(ev.All))
		for pid, p := range ev.All {
			if old, ok := a.prev[pid]; ok && old.Name == p.Name {
				p.Swapped, p.Footprint, p.Cats = old.Swapped, old.Footprint, old.Cats // stale until re-measured
			}
			p.Pending = true
			a.all[pid] = p
		}
	}
	for _, p := range ev.Measured {
		p.Pending = false
		a.all[p.PID] = p
		a.fresh[p.PID] = true
	}
	if ev.Total > 0 {
		a.total = ev.Total
	}
	if ev.Done > a.done {
		a.done = ev.Done
	}
	if ev.Skipped > 0 {
		a.skipped = ev.Skipped
	}
}

// live lists what to draw while the scan runs. The first scan lists every process
// (unmeasured ones show "…"). A refresh keeps the screen steady: only processes that
// hold swap, with their old values until the new ones arrive.
func (a *scanAcc) live() []Proc {
	refresh := len(a.prev) > 0
	out := make([]Proc, 0, len(a.all))
	for _, p := range a.all {
		if refresh && p.Swapped == 0 {
			continue
		}
		out = append(out, p)
	}
	return out
}

// final lists the processes that actually hold swap, biggest first. After a full scan
// that is the measured ones. After a small refresh it is also every holder that was not
// re-measured (still running, old value), so the list does not shrink to the few that were.
func (a *scanAcc) final() []Proc {
	var out []Proc
	for _, p := range a.all {
		if p.Swapped > 0 && (!p.Pending || a.light) {
			p.Pending = false
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Swapped != out[j].Swapped {
			return out[i].Swapped > out[j].Swapped
		}
		return out[i].PID < out[j].PID
	})
	return out
}

// snapshot builds a Snapshot from the accumulated state. During a scan it
// contains every process; afterwards only the swap holders.
func (a *scanAcc) snapshot(finished bool) Snapshot {
	s := Snapshot{Root: os.Geteuid() == 0, At: time.Now(), All: make(map[int]Proc, len(a.all)),
		Total: len(a.all), Skipped: a.skipped, Swap: a.swap, Files: a.files}
	for pid, p := range a.all {
		s.All[pid] = p
	}
	if finished {
		s.Procs = a.final()
	} else {
		s.Procs = a.live()
	}
	return s
}

// snapshotOver is snapshot, except that until the process table has arrived it keeps
// the list that is on screen (only newer swap totals go in). Without that, the first
// event of a scan, which has no processes yet, would blank the list and reset the cursor.
func (a *scanAcc) snapshotOver(old Snapshot, finished bool) Snapshot {
	if a.listed {
		return a.snapshot(finished)
	}
	if a.haveSwap {
		old.Swap = a.swap
	}
	if a.files != nil {
		old.Files = a.files
	}
	return old
}

// scan runs a whole scan and waits for it (used by --once and tests).
func scan() (Snapshot, error) {
	acc := newAcc(nil)
	var err error
	for ev := range startScan(scanOpts{}) {
		acc.apply(ev)
		if ev.Err != nil {
			err = fmt.Errorf("%s: %w", osName, ev.Err)
		}
	}
	return acc.snapshot(true), err
}

// age formats how long ago something happened: "4s", "2m", "1h".
func age(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	}
	return fmt.Sprintf("%dh", int(d.Hours()))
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
