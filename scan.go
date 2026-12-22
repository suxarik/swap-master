package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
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

var psRe = regexp.MustCompile(`^\s*(\d+)\s+(\d+)\s+(\S+)\s+(\d+)\s+(.*)$`)

func scan() (Snapshot, error) {
	snap := Snapshot{Root: os.Geteuid() == 0, At: time.Now()}

	out, err := exec.Command("ps", "-axo", "pid=,ppid=,user=,rss=,comm=").Output()
	if err != nil {
		return snap, fmt.Errorf("ps: %w", err)
	}
	base := map[int]*Proc{}
	for _, line := range strings.Split(string(out), "\n") {
		m := psRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		pid, _ := strconv.Atoi(m[1])
		ppid, _ := strconv.Atoi(m[2])
		rss, _ := strconv.ParseInt(m[4], 10, 64)
		base[pid] = &Proc{PID: pid, PPID: ppid, User: m[3], RSS: rss * 1024, Path: m[5], Name: filepath.Base(m[5]), App: appOf(m[5])}
	}
	snap.Total = len(base)
	snap.All = make(map[int]Proc, len(base))

	var fps []fpProc
	if snap.Root {
		fps, err = footprintAll()
		if err != nil {
			return snap, err
		}
	} else {
		me := ""
		if u, e := user.Current(); e == nil {
			me = u.Username
		}
		var pids []int
		for pid, p := range base {
			if p.User == me {
				pids = append(pids, pid)
			} else {
				snap.Skipped++
			}
		}
		fps = footprintPIDs(pids)
	}

	for _, fp := range fps {
		p, ok := base[fp.PID]
		if !ok {
			continue
		}
		p.Footprint = fp.Footprint
		for name, c := range fp.Categories {
			p.Swapped += c.Swapped
			if c.Swapped > 0 {
				p.Cats = append(p.Cats, Cat{name, c.Swapped})
			}
		}
		sort.Slice(p.Cats, func(i, j int) bool { return p.Cats[i].Swapped > p.Cats[j].Swapped })
		if p.Swapped > 0 {
			snap.Procs = append(snap.Procs, *p)
		}
	}
	sort.Slice(snap.Procs, func(i, j int) bool { return snap.Procs[i].Swapped > snap.Procs[j].Swapped })
	for pid, p := range base {
		snap.All[pid] = *p
	}

	snap.Swap = readSwapUsage()
	snap.Files = readSwapFiles()
	return snap, nil
}

type fpProc struct {
	PID        int   `json:"pid"`
	Footprint  int64 `json:"footprint"`
	Categories map[string]struct {
		Swapped int64 `json:"swapped"`
	} `json:"categories"`
}

type fpDoc struct {
	Processes []fpProc `json:"processes"`
}

func runFootprint(args ...string) ([]fpProc, error) {
	f, err := os.CreateTemp("", "swap-master-*.json")
	if err != nil {
		return nil, err
	}
	name := f.Name()
	f.Close()
	defer os.Remove(name)
	// footprint exits non-zero when some processes vanish or are denied; the JSON is still usable.
	_ = exec.Command("footprint", append(args, "-j", name)...).Run()
	b, err := os.ReadFile(name)
	if err != nil || len(b) == 0 {
		return nil, fmt.Errorf("footprint produced no data")
	}
	var d fpDoc
	if err := json.Unmarshal(b, &d); err != nil {
		return nil, fmt.Errorf("footprint json: %w", err)
	}
	return d.Processes, nil
}

func footprintAll() ([]fpProc, error) { return runFootprint("-a") }

func footprintPIDs(pids []int) []fpProc {
	var (
		mu  sync.Mutex
		out []fpProc
		wg  sync.WaitGroup
		ch  = make(chan int)
	)
	for w := 0; w < 8; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for pid := range ch {
				ps, err := runFootprint("-p", strconv.Itoa(pid))
				if err != nil {
					continue
				}
				mu.Lock()
				out = append(out, ps...)
				mu.Unlock()
			}
		}()
	}
	for _, p := range pids {
		ch <- p
	}
	close(ch)
	wg.Wait()
	return out
}

var swapRe = regexp.MustCompile(`(total|used|free) = ([0-9.]+)([MGK])`)

func readSwapUsage() SwapUsage {
	var u SwapUsage
	out, err := exec.Command("sysctl", "-n", "vm.swapusage").Output()
	if err != nil {
		return u
	}
	s := string(out)
	u.Encrypted = strings.Contains(s, "encrypted")
	for _, m := range swapRe.FindAllStringSubmatch(s, -1) {
		v, _ := strconv.ParseFloat(m[2], 64)
		switch m[3] {
		case "K":
			v *= 1 << 10
		case "M":
			v *= 1 << 20
		case "G":
			v *= 1 << 30
		}
		switch m[1] {
		case "total":
			u.Total = int64(v)
		case "used":
			u.Used = int64(v)
		case "free":
			u.Free = int64(v)
		}
	}
	return u
}

func readSwapFiles() []SwapFile {
	var files []SwapFile
	for _, pat := range []string{"/System/Volumes/VM/swapfile*", "/private/var/vm/swapfile*"} {
		m, _ := filepath.Glob(pat)
		for _, p := range m {
			if st, err := os.Stat(p); err == nil {
				files = append(files, SwapFile{p, st.Size()})
			}
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return files
}

// fullCommand returns the full command line of a process.
func fullCommand(pid int) string {
	out, err := exec.Command("ps", "-o", "command=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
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

// appOf groups a process by its outermost .app bundle, else by executable path.
func appOf(path string) string {
	if i := strings.Index(path, ".app/"); i >= 0 {
		return filepath.Base(path[:i])
	}
	if strings.HasSuffix(path, ".app") {
		return filepath.Base(strings.TrimSuffix(path, ".app"))
	}
	return filepath.Base(path)
}
