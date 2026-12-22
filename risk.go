package main

import (
	"os"
	"strconv"
	"strings"
)

// Risk levels for killing a process.
const (
	riskNormal    = 0
	riskImportant = 1 // system process or something you are using right now
	riskCritical  = 2 // killing it logs you out, freezes the screen or crashes the Mac
)

// Risk says how dangerous it is to kill a process, and why.
type Risk struct {
	Level  int
	Reason string
}

// selfChain returns the PIDs of this program and everything above it
// (shell, terminal, ...): killing any of them closes swap-master itself.
func selfChain(s Snapshot) map[int]bool {
	chain := map[int]bool{}
	pid := os.Getpid()
	for i := 0; i < 64 && pid > 1; i++ {
		chain[pid] = true
		p, ok := s.All[pid]
		if !ok {
			break
		}
		pid = p.PPID
	}
	return chain
}

// riskOf classifies one process.
func riskOf(p Proc, self map[int]bool) Risk {
	if p.PID <= 1 {
		return Risk{riskCritical, "pid " + strconv.Itoa(p.PID) + ": the kernel or init process"}
	}
	if why, ok := critical[p.Name]; ok {
		return Risk{riskCritical, why}
	}
	if self[p.PID] {
		return Risk{riskImportant, "this terminal or shell is running swap-master; killing it closes the app"}
	}
	if why, ok := important[p.Name]; ok {
		return Risk{riskImportant, why}
	}
	if p.User == "root" {
		return Risk{riskImportant, "runs as root; a macOS system service"}
	}
	for _, pre := range systemPrefixes {
		if strings.HasPrefix(p.Path, pre) {
			return Risk{riskImportant, "part of macOS (" + strings.TrimSuffix(pre, "/") + ")"}
		}
	}
	return Risk{}
}

// worstRisk returns the highest risk among procs, plus every flagged process.
type flagged struct {
	P Proc
	R Risk
}

func assessTargets(procs []Proc, self map[int]bool) (int, []flagged) {
	worst := riskNormal
	var fl []flagged
	for _, p := range procs {
		r := riskOf(p, self)
		if r.Level > riskNormal {
			fl = append(fl, flagged{p, r})
			if r.Level > worst {
				worst = r.Level
			}
		}
	}
	// most dangerous first
	for i := 1; i < len(fl); i++ {
		for j := i; j > 0 && fl[j].R.Level > fl[j-1].R.Level; j-- {
			fl[j], fl[j-1] = fl[j-1], fl[j]
		}
	}
	return worst, fl
}
