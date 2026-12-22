//go:build darwin

package main

import (
	"os"
	"testing"
)

func TestRiskOf(t *testing.T) {
	self := map[int]bool{4242: true}
	cases := []struct {
		p    Proc
		want int
	}{
		{Proc{PID: 1, Name: "launchd"}, riskCritical},
		{Proc{PID: 400, Name: "WindowServer", User: "_windowserver"}, riskCritical},
		{Proc{PID: 500, Name: "Finder", User: "me"}, riskImportant},
		{Proc{PID: 600, Name: "mdnsresponder", User: "root"}, riskImportant},
		{Proc{PID: 700, Name: "thing", User: "me", Path: "/usr/libexec/thing"}, riskImportant},
		{Proc{PID: 4242, Name: "zsh", User: "me", Path: "/bin/zsh"}, riskImportant},
		{Proc{PID: 800, Name: "Firefox", User: "me", Path: "/Applications/Firefox.app/Contents/MacOS/firefox"}, riskNormal},
	}
	for _, c := range cases {
		if got := riskOf(c.p, self).Level; got != c.want {
			t.Errorf("%s: risk %d, want %d", c.p.Name, got, c.want)
		}
	}
}

func TestSelfChain(t *testing.T) {
	me := os.Getpid()
	snap := Snapshot{All: map[int]Proc{me: {PID: me, PPID: 900}, 900: {PID: 900, PPID: 800}, 800: {PID: 800, PPID: 1}}}
	c := selfChain(snap)
	for _, pid := range []int{me, 900, 800} {
		if !c[pid] {
			t.Errorf("pid %d missing from chain", pid)
		}
	}
	if c[1] {
		t.Error("launchd must not be in the chain")
	}
}

func TestAssessTargets(t *testing.T) {
	worst, fl := assessTargets([]Proc{{PID: 800, Name: "Firefox"}, {PID: 1, Name: "launchd"}, {PID: 500, Name: "Finder"}}, nil)
	if worst != riskCritical || len(fl) != 2 || fl[0].P.Name != "launchd" {
		t.Errorf("worst=%d flagged=%v", worst, fl)
	}
}
