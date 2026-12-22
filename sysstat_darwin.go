//go:build darwin

package main

import (
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Why not `top`? `top -l 2` costs about 0.6 s of CPU per sample (it walks every process),
// which at one sample every 3 s was a fifth of a core. iostat, ioreg and vm_stat together cost
// under 0.05 s, so the live dashboard stays light.

func atoi64(s string) int64 { n, _ := strconv.ParseInt(s, 10, 64); return n }

var reVMPage = regexp.MustCompile(`page size of (\d+) bytes`)

// vmBreakdown reads vm_stat and returns the same split Activity Monitor uses:
//
//	app memory  = anonymous pages - purgeable pages
//	wired       = pages wired down
//	compressed  = pages occupied by the compressor
//	cached      = file-backed + purgeable pages (the OS can drop these at any time)
//	free        = pages free
//
// "Memory used" is app + wired + compressed. Cached files are not counted as used,
// which is why top's "used" (it includes the cache) looks full on a healthy Mac.
func vmBreakdown(out string) (app, wired, compressed, cached, free int64, ok bool) {
	page := int64(os.Getpagesize())
	if m := reVMPage.FindStringSubmatch(out); m != nil {
		page = atoi64(m[1])
	}
	val := map[string]int64{}
	for _, line := range strings.Split(out, "\n") {
		i := strings.LastIndex(line, ":")
		if i < 0 {
			continue
		}
		key := strings.Trim(strings.TrimSpace(line[:i]), `"`)
		val[key] = atoi64(strings.TrimSuffix(strings.TrimSpace(line[i+1:]), "."))
	}
	anon, fileBacked, purg := val["Anonymous pages"], val["File-backed pages"], val["Pages purgeable"]
	if anon == 0 && fileBacked == 0 {
		return
	}
	app = (anon - purg) * page
	wired = val["Pages wired down"] * page
	compressed = val["Pages occupied by compressor"] * page
	cached = (fileBacked + purg) * page
	free = val["Pages free"] * page
	return app, wired, compressed, cached, free, true
}

var (
	reSwapins  = regexp.MustCompile(`Swapins:\s+(\d+)`)
	reSwapouts = regexp.MustCompile(`Swapouts:\s+(\d+)`)
	reOpsRead  = regexp.MustCompile(`"Operations \(Read\)"=(\d+)`)
	reOpsWrite = regexp.MustCompile(`"Operations \(Write\)"=(\d+)`)
)

// swapCounters returns the cumulative swap-in and swap-out page counts from vm_stat.
func swapCounters(vmstat string) (in, out int64) {
	if m := reSwapins.FindStringSubmatch(vmstat); m != nil {
		in = atoi64(m[1])
	}
	if m := reSwapouts.FindStringSubmatch(vmstat); m != nil {
		out = atoi64(m[1])
	}
	return
}

// diskOps returns cumulative read and write operation counts summed over all block storage drivers.
func diskOps() (reads, writes int64) {
	out, err := exec.Command("ioreg", "-r", "-c", "IOBlockStorageDriver", "-w0").Output()
	if err != nil {
		return
	}
	for _, m := range reOpsRead.FindAllStringSubmatch(string(out), -1) {
		reads += atoi64(m[1])
	}
	for _, m := range reOpsWrite.FindAllStringSubmatch(string(out), -1) {
		writes += atoi64(m[1])
	}
	return
}

// parseIostat reads the last line of `iostat -w 1 -c 2`: ... us sy id 1m 5m 15m.
func parseIostat(out string) (user, sys, idle, load1 float64, ok bool) {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) < 3 {
		return
	}
	f := strings.Fields(lines[len(lines)-1])
	if len(f) < 6 {
		return
	}
	n := f[len(f)-6:]
	vals := make([]float64, 6)
	for i, x := range n {
		v, err := strconv.ParseFloat(x, 64)
		if err != nil {
			return
		}
		vals[i] = v
	}
	return vals[0], vals[1], vals[2], vals[3], true
}

var (
	hwOnce  sync.Once
	hwCores int
	hwMem   int64
)

func hardware() (int, int64) {
	hwOnce.Do(func() {
		if o, err := exec.Command("sysctl", "-n", "hw.ncpu", "hw.memsize").Output(); err == nil {
			if f := strings.Fields(string(o)); len(f) == 2 {
				hwCores, _ = strconv.Atoi(f[0])
				hwMem = atoi64(f[1])
			}
		}
	})
	return hwCores, hwMem
}

// sampleSys measures the machine for about one second (the iostat interval), using only
// cheap tools. Counters (swap pages, disk operations) are read before and after.
func sampleSys() Sys {
	var s Sys
	vm1, _ := exec.Command("vm_stat").Output()
	r1, w1 := diskOps()
	t0 := time.Now()
	io, err := exec.Command("iostat", "-w", "1", "-c", "2").Output()
	if err != nil {
		return s
	}
	vm2, _ := exec.Command("vm_stat").Output()
	r2, w2 := diskOps()
	dt := time.Since(t0).Seconds()
	if dt < 0.1 {
		dt = 1
	}

	s.CPUUser, s.CPUSys, s.CPUIdle, s.Load1, _ = parseIostat(string(io))
	in1, out1 := swapCounters(string(vm1))
	in2, out2 := swapCounters(string(vm2))
	page := float64(os.Getpagesize())
	s.SwapInBps = float64(in2-in1) * page / dt
	s.SwapOutBps = float64(out2-out1) * page / dt
	s.ReadIOPS = float64(r2-r1) / dt
	s.WriteIOPS = float64(w2-w1) / dt

	s.Cores, s.MemTotal = hardware()
	if o, err := exec.Command("sysctl", "-n", "kern.memorystatus_vm_pressure_level", "kern.memorystatus_level").Output(); err == nil {
		if f := strings.Fields(string(o)); len(f) == 2 {
			s.Level, _ = strconv.Atoi(f[0])
			s.FreePct, _ = strconv.Atoi(f[1])
		}
	}
	app, wired, comp, cached, free, ok := vmBreakdown(string(vm2))
	if !ok {
		return s
	}
	s.App, s.Wired, s.Compressor, s.Cached, s.Unused = app, wired, comp, cached, free
	s.MemUsed = app + wired + comp // Activity Monitor's "Memory Used"
	s.Swap = readSwapUsage()
	s.OK = true
	s.At = time.Now()
	return s
}
