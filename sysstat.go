package main

import (
	"fmt"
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
	App, Cached              int64 // app memory, and reclaimable file cache
	FreePct                  int   // "system-wide memory free percentage"
	Level                    int   // kernel pressure level: 1 normal, 2 warn, 4 critical
	SwapInBps, SwapOutBps    float64
	ReadIOPS, WriteIOPS      float64
	Swap                     SwapUsage
}

// CPUBusy is user+sys percent.
func (s Sys) CPUBusy() float64 { return s.CPUUser + s.CPUSys }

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
