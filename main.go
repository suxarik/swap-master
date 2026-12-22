// swap-master: see which processes hold your swap, and free it (macOS and Linux).
package main

import (
	"flag"
	"fmt"
	"os"
	"runtime/debug"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// version is set at release time (-ldflags "-X main.version=...").
var version = "0.10.0"

func main() {
	once := flag.Bool("once", false, "print a report and exit (no TUI)")
	top := flag.Int("n", 25, "rows to print with --once")
	tree := flag.Bool("tree", false, "with --once: print the parent/child tree")
	apps := flag.Bool("apps", false, "with --once: group by application")
	interval := flag.Duration("interval", 2*time.Second, "pause between live samples of CPU, RAM and I/O (each sample takes about 1s)")
	flag.DurationVar(&rescanEvery, "rescan", 0, "pause between background refreshes of the process list (default: automatic, from how long a scan takes)")
	flag.BoolVar(&noRescan, "no-rescan", false, "do not refresh the process list in the background (r still refreshes)")
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()
	if *interval < time.Second {
		*interval = time.Second
	}
	liveInterval = *interval
	debug.SetGCPercent(40) // a small, steady heap matters more than raw speed here
	if *showVersion {
		fmt.Println("swap-master", version)
		return
	}

	if *once {
		snap, err := scan()
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		mode := modeFlat
		if *tree {
			mode = modeTree
		} else if *apps {
			mode = modeApp
		}
		printReport(snap, *top, mode)
		return
	}

	if _, err := tea.NewProgram(newModel(), tea.WithAltScreen(), tea.WithMouseCellMotion()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func printReport(s Snapshot, n int, mode viewMode) {
	fmt.Printf("Swap: %s used of %s (%s free)", human(s.Swap.Used), human(s.Swap.Total), human(s.Swap.Free))
	if s.Swap.Encrypted {
		fmt.Print(", encrypted")
	}
	fmt.Println()
	if y := sampleSys(); y.OK {
		pr := assess(y)
		fmt.Printf("Pressure: %s (%s)\n", pr.Label, strings.Join(pr.Reasons, "; "))
		fmt.Printf("CPU %.0f%% busy, load %.1f/%d\n", y.CPUBusy(), y.Load1, y.Cores)
		fmt.Printf("RAM %s of %s used = app %s + "+labelWired+" %s + "+labelCompressed+" %s | cache %s (reclaimable) | free %s | %d%% available\n",
			human(y.MemUsed), human(y.MemTotal), human(y.App), human(y.Wired), human(y.Compressor), human(y.Cached), human(y.Unused), y.FreePct)
		fmt.Printf("Swap in %s, out %s | disk %.0f IOPS (r %.0f / w %.0f)\n",
			rate(y.SwapInBps), rate(y.SwapOutBps), y.ReadIOPS+y.WriteIOPS, y.ReadIOPS, y.WriteIOPS)
	}
	var sum int64
	for _, f := range s.Files {
		sum += f.Size
	}
	fmt.Printf("Swap files: %d on disk, %s total", len(s.Files), human(sum))
	if len(s.Files) > 0 {
		fmt.Printf(" (%s ...)", s.Files[0].Path)
	}
	fmt.Println()
	if !s.Root {
		fmt.Printf("Not root: %d of %d processes belong to other users and were skipped. Use sudo for the full picture.\n", s.Skipped, s.Total)
	}
	fmt.Println()
	fmt.Printf("%7s  %-10s %10s %10s  %-34s %s\n", "PID", "USER", "SWAPPED", "TOTAL", "NAME", "PATH")
	open := map[string]bool{}
	if mode == modeApp {
		for _, r := range buildRows(s, mode, "", sortSwap, nil, nil) {
			open[r.Key] = true
		}
	}
	rows := buildRows(s, mode, "", sortSwap, map[string]bool{}, open)
	for i, r := range rows {
		if i >= n {
			break
		}
		pid, usr, own, tot, path := "", "", "", "", ""
		if r.Proc != nil {
			pid, usr, own, path = fmt.Sprint(r.Proc.PID), trunc(r.Proc.User, 10), human(r.Own), r.Proc.Path
		}
		if mode != modeFlat && (r.HasKids || r.Proc == nil) {
			tot = human(r.Agg)
		}
		label := strings.Repeat("  ", r.Depth) + r.Label
		if r.Proc == nil {
			label = fmt.Sprintf("%s (%d)", label, r.Count)
		}
		fmt.Printf("%7s  %-10s %10s %10s  %-34s %s\n", pid, usr, own, tot, trunc(label, 34), path)
	}
	var tot int64
	for _, p := range s.Procs {
		tot += p.Swapped
	}
	fmt.Printf("\n%d processes hold %s swapped out or compressed in RAM (swap files hold only part of that).\n",
		len(s.Procs), human(tot))
}
