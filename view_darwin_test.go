//go:build darwin

package main

import (
	"strings"
	"testing"
)

func TestConfirmBoxRenders(t *testing.T) {
	m := newModel()
	m.w, m.h, m.loading = 120, 40, false
	m.snap = Snapshot{
		Procs: []Proc{{PID: 565, Name: "Finder", User: "me", Path: "/System/Library/CoreServices/Finder.app/Contents/MacOS/Finder", Swapped: 1 << 28}},
		All:   map[int]Proc{565: {PID: 565, PPID: 1, Name: "Finder"}},
	}
	rows := m.rows()
	if len(rows) != 1 {
		t.Fatalf("rows = %d", len(rows))
	}
	c := &confirm{action: "term", procs: rows[0].Members}
	c.worst, c.flags = assessTargets(c.procs, selfChain(m.snap))
	m.conf = c
	v := m.View()
	for _, want := range []string{"Important system process", "Finder[565]", "y to confirm"} {
		if !strings.Contains(v, want) {
			t.Errorf("view lacks %q", want)
		}
	}
	if strings.Contains(v, "SWAPPED") && strings.Contains(v, "/System/Library/CoreServices/Finder.app/Contents/MacOS/Finder  ") {
		t.Errorf("table still visible under the confirmation")
	}
	c.worst = riskCritical
	c.procs = []Proc{{PID: 400, Name: "WindowServer"}}
	c.flags = []flagged{{c.procs[0], riskOf(c.procs[0], nil)}}
	if v := m.View(); !strings.Contains(v, "Type yes") || !strings.Contains(v, "CRITICAL SYSTEM PROCESS") {
		t.Errorf("critical box missing:\n%s", v)
	}
}
