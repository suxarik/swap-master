//go:build darwin

package main

import (
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	reCPU   = regexp.MustCompile(`CPU usage: ([0-9.]+)% user, ([0-9.]+)% sys, ([0-9.]+)% idle`)
	reLoad  = regexp.MustCompile(`Load Avg: ([0-9.]+),`)
	reMem   = regexp.MustCompile(`PhysMem: ([0-9.]+)([MG]) used \(([0-9.]+)([MG]) wired, ([0-9.]+)([MG]) compressor\), ([0-9.]+)([MG]) unused`)
	reSwapV = regexp.MustCompile(`(\d+)\(\d+\) swapins, (\d+)\(\d+\) swapouts`)
	reDisk  = regexp.MustCompile(`Disks: (\d+)/\S+ read, (\d+)/\S+ written`)
	reFree  = regexp.MustCompile(`free percentage: (\d+)%`)
)

func unit(v, u string) int64 {
	f, _ := strconv.ParseFloat(v, 64)
	if u == "G" {
		return int64(f * (1 << 30))
	}
	return int64(f * (1 << 20))
}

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

// sampleSys measures the system for about one second.
// `top -l 2` gives a real CPU interval plus cumulative disk-operation and
// swap-page counters, whose difference between the two samples is the rate.
func sampleSys() Sys {
	var s Sys
	out, err := exec.Command("top", "-l", "2", "-s", "1", "-n", "0").Output()
	if err != nil {
		return s
	}
	samples := strings.Split(string(out), "Processes:")
	if len(samples) < 3 {
		return s
	}
	a, b := samples[1], samples[2]

	if m := reCPU.FindStringSubmatch(b); m != nil {
		s.CPUUser, _ = strconv.ParseFloat(m[1], 64)
		s.CPUSys, _ = strconv.ParseFloat(m[2], 64)
		s.CPUIdle, _ = strconv.ParseFloat(m[3], 64)
	}
	if m := reLoad.FindStringSubmatch(b); m != nil {
		s.Load1, _ = strconv.ParseFloat(m[1], 64)
	}
	if m := reMem.FindStringSubmatch(b); m != nil {
		s.MemUsed = unit(m[1], m[2])
		s.Wired = unit(m[3], m[4])
		s.Compressor = unit(m[5], m[6])
		s.Unused = unit(m[7], m[8])
	}
	pa, pb := reSwapV.FindStringSubmatch(a), reSwapV.FindStringSubmatch(b)
	if pa != nil && pb != nil {
		page := int64(os.Getpagesize())
		s.SwapInBps = float64(atoi64(pb[1])-atoi64(pa[1])) * float64(page)
		s.SwapOutBps = float64(atoi64(pb[2])-atoi64(pa[2])) * float64(page)
	}
	da, db := reDisk.FindStringSubmatch(a), reDisk.FindStringSubmatch(b)
	if da != nil && db != nil {
		s.ReadIOPS = float64(atoi64(db[1]) - atoi64(da[1]))
		s.WriteIOPS = float64(atoi64(db[2]) - atoi64(da[2]))
	}

	if o, err := exec.Command("sysctl", "-n", "hw.ncpu", "hw.memsize", "kern.memorystatus_vm_pressure_level").Output(); err == nil {
		f := strings.Fields(string(o))
		if len(f) == 3 {
			c, _ := strconv.Atoi(f[0])
			s.Cores = c
			s.MemTotal = atoi64(f[1])
			l, _ := strconv.Atoi(f[2])
			s.Level = l
		}
	}
	if o, err := exec.Command("memory_pressure").Output(); err == nil {
		if m := reFree.FindStringSubmatch(string(o)); m != nil {
			s.FreePct, _ = strconv.Atoi(m[1])
		}
	}
	if o, err := exec.Command("vm_stat").Output(); err == nil {
		if app, wired, comp, cached, free, ok := vmBreakdown(string(o)); ok {
			s.App, s.Wired, s.Compressor, s.Cached, s.Unused = app, wired, comp, cached, free
			s.MemUsed = app + wired + comp // Activity Monitor's "Memory Used"
		}
	}
	s.Swap = readSwapUsage()
	s.OK = true
	s.At = time.Now()
	return s
}
