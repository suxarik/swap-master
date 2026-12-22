package main

import (
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Sys is a snapshot of live system load, used to judge real memory pressure.
type Sys struct {
	OK                       bool
	At                       time.Time
	CPUUser, CPUSys, CPUIdle float64 // percent
	Load1                    float64
	Cores                    int
	MemTotal, MemUsed        int64
	Wired, Compressor        int64
	Unused                   int64
	FreePct                  int // "system-wide memory free percentage"
	Level                    int // kernel pressure level: 1 normal, 2 warn, 4 critical
	SwapInBps, SwapOutBps    float64
	ReadIOPS, WriteIOPS      float64
	Swap                     SwapUsage
}

// CPUBusy is user+sys percent.
func (s Sys) CPUBusy() float64 { return s.CPUUser + s.CPUSys }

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
		const page = 16384 // Apple Silicon page size
		s.SwapInBps = float64(atoi64(pb[1])-atoi64(pa[1])) * page
		s.SwapOutBps = float64(atoi64(pb[2])-atoi64(pa[2])) * page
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
	s.Swap = readSwapUsage()
	s.OK = true
	s.At = time.Now()
	return s
}

// Pressure is a plain-language verdict on how stressed the machine is.
type Pressure struct {
	Level   int // 0 low, 1 medium, 2 high
	Label   string
	Reasons []string
}

// assess combines several signals: no single number says whether swap actually hurts.
// Used swap alone is harmless if nothing is moving in or out; the signs of real
// pressure are the kernel's own level, active swap traffic, and a full swap.
func assess(s Sys) Pressure {
	p := Pressure{}
	bump := func(l int, why string) {
		if l > p.Level {
			p.Level = l
		}
		p.Reasons = append(p.Reasons, why)
	}
	const MB = 1 << 20
	if !s.OK {
		return Pressure{Label: "measuring…"}
	}
	switch s.Level {
	case 4:
		bump(2, "kernel reports CRITICAL memory pressure")
	case 2:
		bump(1, "kernel reports memory pressure warning")
	}
	if out := s.SwapOutBps / MB; out > 50 {
		bump(2, fmt.Sprintf("heavy swap-out %.0f MB/s", out))
	} else if out > 5 {
		bump(1, fmt.Sprintf("swapping out %.0f MB/s", out))
	}
	if in := s.SwapInBps / MB; in > 50 {
		bump(2, fmt.Sprintf("heavy swap-in %.0f MB/s (apps are stalling)", in))
	} else if in > 5 {
		bump(1, fmt.Sprintf("swapping in %.0f MB/s", in))
	}
	if s.Swap.Total > 0 {
		f := float64(s.Swap.Used) / float64(s.Swap.Total)
		if f > 0.95 {
			bump(2, "swap almost full")
		} else if f > 0.8 {
			bump(1, fmt.Sprintf("swap %.0f%% full", f*100))
		}
	}
	if s.MemTotal > 0 && float64(s.Compressor)/float64(s.MemTotal) > 0.35 {
		bump(1, fmt.Sprintf("compressor holds %s", human(s.Compressor)))
	}
	if s.FreePct > 0 && s.FreePct < 10 {
		bump(2, fmt.Sprintf("only %d%% memory free", s.FreePct))
	} else if s.FreePct > 0 && s.FreePct < 20 {
		bump(1, fmt.Sprintf("%d%% memory free", s.FreePct))
	}
	if s.CPUBusy() > 90 {
		bump(1, fmt.Sprintf("CPU %.0f%% busy", s.CPUBusy()))
	}
	if s.Cores > 0 && s.Load1/float64(s.Cores) > 1.5 {
		bump(1, fmt.Sprintf("load %.1f on %d cores", s.Load1, s.Cores))
	}
	p.Label = [...]string{"LOW", "MEDIUM", "HIGH"}[p.Level]
	if len(p.Reasons) == 0 {
		p.Reasons = []string{"swap is idle and memory is fine"}
	}
	return p
}
