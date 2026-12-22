//go:build linux

package main

import (
	"os"
	"testing"
	"time"
)

// These run against the real /proc and /sys of the machine the tests run on.

func TestRealProcfsSmoke(t *testing.T) {
	res, err := collectProcsFS(realFS, os.Geteuid() == 0)
	if err != nil {
		t.Fatal(err)
	}
	me, ok := res.All[os.Getpid()]
	if !ok {
		t.Fatalf("own pid %d not found among %d processes", os.Getpid(), res.Total)
	}
	if me.RSS <= 0 || me.Name == "" || me.Path == "" || me.PPID < 0 {
		t.Errorf("own process looks wrong: %+v", me)
	}
	if c := fullCommand(os.Getpid()); c == "" {
		t.Error("empty command line for own process")
	}
	if s, ok := samplePIDData(os.Getpid()); !ok || s.RSS <= 0 {
		t.Errorf("sample of own process: %+v %v", s, ok)
	}
}

func TestRealSystemSample(t *testing.T) {
	y := sampleSysFS(realFS, 200*time.Millisecond)
	if !y.OK || y.MemTotal <= 0 || y.Cores <= 0 {
		t.Fatalf("system sample: %+v", y)
	}
	if y.CPUUser+y.CPUSys+y.CPUIdle < 90 || y.CPUUser+y.CPUSys+y.CPUIdle > 110 {
		t.Errorf("cpu percentages do not add up: %.1f/%.1f/%.1f", y.CPUUser, y.CPUSys, y.CPUIdle)
	}
	if y.FreePct < 0 || y.FreePct > 100 || y.Level < 1 {
		t.Errorf("available %d%% level %d", y.FreePct, y.Level)
	}
	if u := readSwapUsage(); u.Used < 0 || u.Used > u.Total {
		t.Errorf("swap usage %+v", u)
	}
	_ = readSwapFiles() // may legitimately be empty
}
