//go:build darwin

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

var psRe = regexp.MustCompile(`^\s*(\d+)\s+(\d+)\s+(\S+)\s+(\d+)\s+(.*)$`)

// collectProcs lists processes with ps (instant), then measures swap with footprint,
// biggest resident processes first and in batches, streaming each batch as it
// finishes so the UI can show results at once. footprint is the only per-process
// source of swapped bytes on macOS. Without root only the current user's processes
// can be measured.
func collectProcs(root bool, o scanOpts, emit func(scanEvent)) error {
	out, err := exec.Command("ps", "-axo", "pid=,ppid=,user=,rss=,comm=").Output()
	if err != nil {
		return fmt.Errorf("ps: %w", err)
	}
	all := map[int]Proc{}
	for _, line := range strings.Split(string(out), "\n") {
		m := psRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		pid, _ := strconv.Atoi(m[1])
		ppid, _ := strconv.Atoi(m[2])
		rss, _ := strconv.ParseInt(m[4], 10, 64)
		all[pid] = Proc{PID: pid, PPID: ppid, User: m[3], RSS: rss * 1024, Path: m[5], Name: filepath.Base(m[5]), App: appOf(m[5])}
	}
	emit(scanEvent{All: all})

	me := ""
	if u, e := user.Current(); e == nil {
		me = u.Username
	}
	var cand []Proc
	skipped := 0
	for _, p := range all {
		if root || p.User == me {
			cand = append(cand, p)
		} else {
			skipped++
		}
	}
	// the biggest processes are the likeliest swap holders: measure them first
	sort.Slice(cand, func(i, j int) bool {
		if cand[i].RSS != cand[j].RSS {
			return cand[i].RSS > cand[j].RSS
		}
		return cand[i].PID < cand[j].PID
	})
	hurry := 120 // the first `hurry` processes run at normal priority
	if o.Light {
		// a refresh: the known holders and the biggest processes, all at low priority
		const topN = 10
		var keep []Proc
		for i, p := range cand {
			if i < topN || o.Known[p.PID] {
				keep = append(keep, p)
			}
		}
		cand, hurry = keep, 0
	}
	emit(scanEvent{Total: len(cand), Skipped: skipped})

	const batchSize = 8
	type batch struct {
		procs []Proc
		nice  bool
	}
	jobs := make(chan batch)
	var wg sync.WaitGroup
	var mu sync.Mutex
	done := 0
	for w := 0; w < 4; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for b := range jobs {
				pids := make([]int, len(b.procs))
				for i, p := range b.procs {
					pids[i] = p.PID
				}
				res := measureBatch(pids, b.nice)
				byPID := map[int]fpProc{}
				for _, fp := range res {
					byPID[fp.PID] = fp
				}
				var measured []Proc
				for _, p := range b.procs {
					fp, ok := byPID[p.PID]
					if !ok {
						continue // exited, or not readable
					}
					p.Footprint = fp.Footprint
					for name, c := range fp.Categories {
						p.Swapped += c.Swapped
						if c.Swapped > 0 {
							p.Cats = append(p.Cats, Cat{name, c.Swapped})
						}
					}
					sort.Slice(p.Cats, func(i, j int) bool { return p.Cats[i].Swapped > p.Cats[j].Swapped })
					measured = append(measured, p)
				}
				mu.Lock()
				done += len(b.procs)
				d := done
				emit(scanEvent{Measured: measured, Done: d})
				mu.Unlock()
			}
		}()
	}
	for i := 0; i < len(cand); i += batchSize {
		end := i + batchSize
		if end > len(cand) {
			end = len(cand)
		}
		jobs <- batch{procs: cand[i:end], nice: i >= hurry}
	}
	close(jobs)
	wg.Wait()
	return nil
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

// runFootprint runs footprint once and returns what it measured. It exits non-zero when a
// process vanishes or is denied; the JSON it wrote is still usable. nice lowers the priority
// of work that is not urgent, so a full scan does not slow down the machine it inspects.
func runFootprint(nice bool, args ...string) ([]fpProc, error) {
	f, err := os.CreateTemp("", "swap-master-*.json")
	if err != nil {
		return nil, err
	}
	name := f.Name()
	f.Close()
	defer os.Remove(name)
	args = append(args, "-j", name)
	cmd := exec.Command("footprint", args...)
	if nice {
		cmd = exec.Command("/usr/bin/nice", append([]string{"-n", "10", "footprint"}, args...)...)
	}
	_ = cmd.Run()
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

// measureBatch measures several processes in one footprint call (cheaper in wall time than one
// call each); if that call yields nothing, for instance because one PID vanished, it falls back
// to measuring them one by one.
func measureBatch(pids []int, nice bool) []fpProc {
	args := make([]string, 0, 2*len(pids))
	for _, p := range pids {
		args = append(args, "-p", strconv.Itoa(p))
	}
	if res, err := runFootprint(nice, args...); err == nil && len(res) > 0 {
		return res
	}
	var out []fpProc
	for _, p := range pids {
		if res, err := runFootprint(nice, "-p", strconv.Itoa(p)); err == nil {
			out = append(out, res...)
		}
	}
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

// samplePIDData measures one process; footprint -p is cheap (about 0.1 s).
func samplePIDData(pid int) (PSample, bool) {
	fps, err := runFootprint(false, "-p", strconv.Itoa(pid))
	if err != nil || len(fps) == 0 {
		return PSample{}, false
	}
	fp := fps[0]
	var swapped int64
	for _, c := range fp.Categories {
		swapped += c.Swapped
	}
	var rss int64
	if out, err := exec.Command("ps", "-o", "rss=", "-p", strconv.Itoa(pid)).Output(); err == nil {
		n, _ := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
		rss = n * 1024
	}
	return PSample{At: time.Now(), Swapped: swapped, Footprint: fp.Footprint, RSS: rss}, true
}
