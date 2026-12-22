package main

// Parsers and collectors for Linux's /proc and /sys.
//
// This file has no build tag on purpose: everything here only reads files below a
// root directory (fsRoots), so tests on any OS can point it at a fake tree.

import (
	"errors"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// procResult is what collectProcsFS returns: everything read in one go.
type procResult struct {
	Procs   []Proc       // only processes with swapped memory > 0
	All     map[int]Proc // every process seen
	Total   int
	Skipped int // processes with swap but no readable per-mapping breakdown
}

type fsRoots struct{ proc, sys string }

var realFS = fsRoots{"/proc", "/sys"}

func readFile(p string) string {
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	return string(b)
}

// parseKV parses "Key:   123 kB" style files (meminfo, status, smaps_rollup).
// Values with a kB unit are returned in bytes.
func parseKV(text string) map[string]int64 {
	m := map[string]int64{}
	for _, line := range strings.Split(text, "\n") {
		i := strings.IndexByte(line, ':')
		if i < 0 {
			continue
		}
		f := strings.Fields(line[i+1:])
		if len(f) == 0 {
			continue
		}
		v, err := strconv.ParseInt(f[0], 10, 64)
		if err != nil {
			continue
		}
		if len(f) > 1 && f[1] == "kB" {
			v *= 1024
		}
		m[strings.TrimSpace(line[:i])] = v
	}
	return m
}

// statusInfo is what /proc/<pid>/status tells us.
type statusInfo struct {
	Name      string
	UID, PPID int
	RSS, Swap int64
}

func parseStatus(text string) statusInfo {
	var s statusInfo
	kv := parseKV(text)
	s.RSS, s.Swap = kv["VmRSS"], kv["VmSwap"]
	s.PPID = int(kv["PPid"])
	for _, line := range strings.Split(text, "\n") {
		switch {
		case strings.HasPrefix(line, "Name:"):
			s.Name = strings.TrimSpace(strings.TrimPrefix(line, "Name:"))
		case strings.HasPrefix(line, "Uid:"):
			if f := strings.Fields(strings.TrimPrefix(line, "Uid:")); len(f) > 0 {
				s.UID, _ = strconv.Atoi(f[0])
			}
		}
	}
	return s
}

// isMapHeader reports whether a smaps line starts a new mapping ("addr-addr perms off dev inode path").
func isMapHeader(f []string) bool {
	return len(f) >= 5 && len(f[1]) == 4 && strings.Contains(f[0], "-") && !strings.HasSuffix(f[0], ":")
}

// parseSmaps adds up the Swap of every mapping, grouped by what the mapping is
// (heap, stack, anonymous memory, or the file it maps), largest first.
func parseSmaps(text string) []Cat {
	sums := map[string]int64{}
	label := "[anon]"
	for _, line := range strings.Split(text, "\n") {
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		if isMapHeader(f) {
			path := strings.TrimSuffix(strings.Join(f[5:], " "), " (deleted)")
			switch {
			case path == "":
				label = "[anon]"
			case strings.HasPrefix(path, "["):
				label = path
			default:
				label = filepath.Base(path)
			}
			continue
		}
		if f[0] == "Swap:" && len(f) >= 2 {
			if v, err := strconv.ParseInt(f[1], 10, 64); err == nil && v > 0 {
				sums[label] += v * 1024
			}
		}
	}
	var cats []Cat
	for k, v := range sums {
		cats = append(cats, Cat{k, v})
	}
	sort.Slice(cats, func(i, j int) bool { return cats[i].Swapped > cats[j].Swapped })
	return cats
}

// cpuTimes are cumulative jiffies from the first line of /proc/stat.
type cpuTimes struct{ user, sys, idle, total float64 }

func parseCPUStat(text string) cpuTimes {
	for _, line := range strings.Split(text, "\n") {
		if !strings.HasPrefix(line, "cpu ") {
			continue
		}
		f := strings.Fields(line)[1:]
		n := make([]float64, 10)
		for i := 0; i < len(f) && i < 10; i++ {
			n[i], _ = strconv.ParseFloat(f[i], 64)
		}
		// user nice system idle iowait irq softirq steal guest guest_nice
		c := cpuTimes{user: n[0] + n[1], sys: n[2] + n[5] + n[6], idle: n[3] + n[4]}
		c.total = c.user + c.sys + c.idle + n[7]
		return c
	}
	return cpuTimes{}
}

func parseLoadavg(text string) float64 {
	f := strings.Fields(text)
	if len(f) == 0 {
		return 0
	}
	v, _ := strconv.ParseFloat(f[0], 64)
	return v
}

// parsePSI returns the 10-second "some" and "full" stall percentages of /proc/pressure/*.
func parsePSI(text string) (some, full float64) {
	for _, line := range strings.Split(text, "\n") {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		for _, kv := range f[1:] {
			if strings.HasPrefix(kv, "avg10=") {
				v, _ := strconv.ParseFloat(strings.TrimPrefix(kv, "avg10="), 64)
				if f[0] == "some" {
					some = v
				} else if f[0] == "full" {
					full = v
				}
			}
		}
	}
	return
}

// levelFromPSI maps memory stall time onto the kernel pressure levels used elsewhere
// (1 normal, 2 warning, 4 critical).
func levelFromPSI(some, full float64) int {
	switch {
	case some >= 30 || full >= 10:
		return 4
	case some >= 10 || full >= 3:
		return 2
	}
	return 1
}

func parseVmstat(text string) (swpin, swpout int64) {
	for _, line := range strings.Split(text, "\n") {
		f := strings.Fields(line)
		if len(f) != 2 {
			continue
		}
		switch f[0] {
		case "pswpin":
			swpin, _ = strconv.ParseInt(f[1], 10, 64)
		case "pswpout":
			swpout, _ = strconv.ParseInt(f[1], 10, 64)
		}
	}
	return
}

// parseDiskstats sums completed reads and writes of the devices wanted by whole().
func parseDiskstats(text string, whole func(name string) bool) (reads, writes int64) {
	for _, line := range strings.Split(text, "\n") {
		f := strings.Fields(line)
		if len(f) < 8 || !whole(f[2]) {
			continue
		}
		r, _ := strconv.ParseInt(f[3], 10, 64)
		w, _ := strconv.ParseInt(f[7], 10, 64)
		reads += r
		writes += w
	}
	return
}

func parseSwaps(text string) []SwapFile {
	var out []SwapFile
	for i, line := range strings.Split(text, "\n") {
		f := strings.Fields(line)
		if i == 0 || len(f) < 3 {
			continue
		}
		kib, _ := strconv.ParseInt(f[2], 10, 64)
		out = append(out, SwapFile{Path: f[0], Size: kib * 1024})
	}
	return out
}

// memBreakdown splits RAM the way the dashboard shows it. Linux has no "wired" and
// no compressor of its own, so: kernel = memory the kernel cannot give back,
// compressed = RAM used by zram, cache = reclaimable file cache and buffers.
func memBreakdown(mi map[string]int64, zramUsed int64) (app, kernel, comp, cached, free int64) {
	app = mi["AnonPages"] + mi["Shmem"]
	kernel = mi["SUnreclaim"] + mi["KernelStack"] + mi["PageTables"] + mi["Percpu"]
	comp = zramUsed
	cached = mi["Cached"] - mi["Shmem"] + mi["Buffers"] + mi["SReclaimable"]
	if cached < 0 {
		cached = 0
	}
	free = mi["MemFree"]
	return
}

// swapOffCheck decides whether `swapoff -a` is safe: every swapped page has to fit
// back into free RAM, otherwise the kernel starts killing processes.
func swapOffCheck(mi map[string]int64) error {
	used := mi["SwapTotal"] - mi["SwapFree"]
	if used <= 0 {
		return errors.New("swap is already empty")
	}
	need := used + used/5 + 256<<20
	if avail := mi["MemAvailable"]; avail < need {
		return fmt.Errorf("not enough free RAM to empty swap safely: %s needed, %s available (swapoff would invoke the OOM killer)", human(need), human(avail))
	}
	return nil
}

func appOfLinux(path string) string {
	if strings.HasPrefix(path, "[") {
		return strings.Trim(path, "[]")
	}
	return filepath.Base(path)
}

// ---- collectors: read the files below a root ----

func swapUsageFS(r fsRoots) SwapUsage {
	mi := parseKV(readFile(r.proc + "/meminfo"))
	return SwapUsage{Total: mi["SwapTotal"], Free: mi["SwapFree"], Used: mi["SwapTotal"] - mi["SwapFree"]}
}

func swapFilesFS(r fsRoots) []SwapFile { return parseSwaps(readFile(r.proc + "/swaps")) }

func fullCommandFS(r fsRoots, pid int) string {
	b := readFile(fmt.Sprintf("%s/%d/cmdline", r.proc, pid))
	return strings.TrimSpace(strings.ReplaceAll(strings.TrimRight(b, "\x00"), "\x00", " "))
}

func zramUsedFS(r fsRoots) int64 {
	var n int64
	files, _ := filepath.Glob(r.sys + "/block/zram*/mm_stat")
	for _, f := range files {
		// orig_data_size compr_data_size mem_used_total ...
		if p := strings.Fields(readFile(f)); len(p) >= 3 {
			v, _ := strconv.ParseInt(p[2], 10, 64)
			n += v
		}
	}
	return n
}

var (
	userMu    sync.Mutex
	userCache = map[int]string{}
)

func userName(uid int) string {
	userMu.Lock()
	defer userMu.Unlock()
	if n, ok := userCache[uid]; ok {
		return n
	}
	n := strconv.Itoa(uid)
	if u, err := user.LookupId(n); err == nil {
		n = u.Username
	}
	userCache[uid] = n
	return n
}

// collectProcsFS reads every /proc/<pid>. VmSwap in /proc/<pid>/status is readable by
// everyone, so swap totals are exact without root; only the per-mapping breakdown
// (smaps) needs the process to be yours or root.
func collectProcsFS(r fsRoots, root bool) (procResult, error) {
	var res procResult
	entries, err := os.ReadDir(r.proc)
	if err != nil {
		return res, err
	}
	res.All = map[int]Proc{}
	var withSwap []int
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		dir := fmt.Sprintf("%s/%d", r.proc, pid)
		st := readFile(dir + "/status")
		if st == "" {
			continue // exited while we were reading
		}
		si := parseStatus(st)
		path, err := os.Readlink(dir + "/exe")
		path = strings.TrimSuffix(path, " (deleted)")
		if err != nil || path == "" {
			if a := strings.SplitN(readFile(dir+"/cmdline"), "\x00", 2); a[0] != "" {
				path = a[0]
			} else {
				path = "[" + si.Name + "]" // kernel thread
			}
		}
		p := Proc{PID: pid, PPID: si.PPID, User: userName(si.UID), Name: si.Name, Path: path, App: appOfLinux(path),
			RSS: si.RSS, Footprint: si.RSS, Swapped: si.Swap}
		if pss := parseKV(readFile(dir + "/smaps_rollup"))["Pss"]; pss > 0 {
			p.Footprint = pss // proportional set size is the fair per-process figure
		}
		res.All[pid] = p
		if p.Swapped > 0 {
			withSwap = append(withSwap, pid)
		}
	}
	res.Total = len(res.All)

	// per-mapping breakdown for the swapped processes, in parallel
	type out struct {
		pid  int
		cats []Cat
		ok   bool
	}
	jobs, results := make(chan int), make(chan out)
	var wg sync.WaitGroup
	for w := 0; w < 8; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for pid := range jobs {
				txt := readFile(fmt.Sprintf("%s/%d/smaps", r.proc, pid))
				results <- out{pid, parseSmaps(txt), txt != ""}
			}
		}()
	}
	go func() {
		for _, pid := range withSwap {
			jobs <- pid
		}
		close(jobs)
		wg.Wait()
		close(results)
	}()
	for o := range results {
		p := res.All[o.pid]
		if o.ok && len(o.cats) > 0 {
			p.Cats = o.cats
		} else {
			if !o.ok {
				res.Skipped++
			}
			p.Cats = []Cat{{"[no breakdown]", p.Swapped}}
		}
		res.All[o.pid] = p
	}
	for _, pid := range withSwap {
		res.Procs = append(res.Procs, res.All[pid])
	}
	return res, nil
}

func samplePIDFS(r fsRoots, pid int) (PSample, bool) {
	dir := fmt.Sprintf("%s/%d", r.proc, pid)
	st := readFile(dir + "/status")
	if st == "" {
		return PSample{}, false
	}
	si := parseStatus(st)
	s := PSample{At: time.Now(), Swapped: si.Swap, RSS: si.RSS, Footprint: si.RSS}
	if pss := parseKV(readFile(dir + "/smaps_rollup"))["Pss"]; pss > 0 {
		s.Footprint = pss
	}
	return s, true
}

// readings are the cumulative counters sampled twice to get rates.
type readings struct {
	cpu           cpuTimes
	swpin, swpout int64
	reads, writes int64
}

func wholeDisk(r fsRoots) func(string) bool {
	return func(name string) bool {
		for _, p := range []string{"loop", "ram", "zram", "dm-"} {
			if strings.HasPrefix(name, p) {
				return false
			}
		}
		_, err := os.Stat(r.sys + "/block/" + name) // partitions are not in /sys/block
		return err == nil
	}
}

func takeReadings(r fsRoots) readings {
	var x readings
	x.cpu = parseCPUStat(readFile(r.proc + "/stat"))
	x.swpin, x.swpout = parseVmstat(readFile(r.proc + "/vmstat"))
	x.reads, x.writes = parseDiskstats(readFile(r.proc+"/diskstats"), wholeDisk(r))
	return x
}

// diffSys turns two readings dt seconds apart into rates and percentages.
func diffSys(a, b readings, dt float64, pageSize int) Sys {
	var s Sys
	if dt <= 0 {
		dt = 1
	}
	if tot := b.cpu.total - a.cpu.total; tot > 0 {
		s.CPUUser = (b.cpu.user - a.cpu.user) / tot * 100
		s.CPUSys = (b.cpu.sys - a.cpu.sys) / tot * 100
		s.CPUIdle = (b.cpu.idle - a.cpu.idle) / tot * 100
	}
	s.SwapInBps = float64(b.swpin-a.swpin) * float64(pageSize) / dt
	s.SwapOutBps = float64(b.swpout-a.swpout) * float64(pageSize) / dt
	s.ReadIOPS = float64(b.reads-a.reads) / dt
	s.WriteIOPS = float64(b.writes-a.writes) / dt
	return s
}

// sampleSysFS measures the machine over `interval`.
func sampleSysFS(r fsRoots, interval time.Duration) Sys {
	a, t0 := takeReadings(r), time.Now()
	time.Sleep(interval)
	b := takeReadings(r)
	s := diffSys(a, b, time.Since(t0).Seconds(), os.Getpagesize())

	mi := parseKV(readFile(r.proc + "/meminfo"))
	if mi["MemTotal"] == 0 {
		return s
	}
	s.OK, s.At = true, time.Now()
	s.Cores = runtime.NumCPU()
	s.Load1 = parseLoadavg(readFile(r.proc + "/loadavg"))
	s.MemTotal = mi["MemTotal"]
	s.App, s.Wired, s.Compressor, s.Cached, s.Unused = memBreakdown(mi, zramUsedFS(r))
	s.MemUsed = s.App + s.Wired + s.Compressor
	s.FreePct = int(mi["MemAvailable"] * 100 / mi["MemTotal"])
	s.Level = 1
	if psi := readFile(r.proc + "/pressure/memory"); psi != "" {
		s.Level = levelFromPSI(parsePSI(psi))
	} else if s.FreePct < 10 {
		s.Level = 4 // kernels without PSI: fall back to the available-memory figure
	} else if s.FreePct < 20 {
		s.Level = 2
	}
	s.Swap = swapUsageFS(r)
	return s
}
