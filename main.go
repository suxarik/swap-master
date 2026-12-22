// swap-master: see which processes hold your macOS swap, and free it.
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	once := flag.Bool("once", false, "print a report and exit (no TUI)")
	top := flag.Int("n", 25, "rows to print with --once")
	tree := flag.Bool("tree", false, "with --once: print the parent/child tree")
	apps := flag.Bool("apps", false, "with --once: group by application")
	flag.Parse()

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

	if _, err := tea.NewProgram(newModel(), tea.WithAltScreen()).Run(); err != nil {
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
