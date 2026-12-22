package main

import (
	"strings"
	"testing"
	"time"
)

func TestBigChart(t *testing.T) {
	rows := bigChart([]float64{0, 5, 10}, 4, 2, 10)
	if len(rows) != 2 {
		t.Fatalf("rows = %d", len(rows))
	}
	// newest (max) column is full height, oldest is empty, width is right-aligned
	if rows[0] != "   █" || rows[1] != "  ██" {
		t.Errorf("rows = %q", rows)
	}
}

func TestNiceMax(t *testing.T) {
	for _, v := range []float64{0, 1, 3 << 20, 420 << 20, 5 << 30} {
		if m := niceMax(v); m < v {
			t.Errorf("niceMax(%v) = %v is below the value", v, m)
		}
	}
	if got := niceMax(420 << 20); got != 500<<20 {
		t.Errorf("niceMax(420M) = %v", got/(1<<20))
	}
}

func TestPIDHistoryIsBoundToTheProcess(t *testing.T) {
	m := newModel()
	now := time.Now()
	m.recordPID(10, "gopls", PSample{At: now, Swapped: 1})
	m.recordPID(10, "gopls", PSample{At: now.Add(time.Second), Swapped: 2})
	if len(m.pidHist[10]) != 2 {
		t.Fatalf("history = %d", len(m.pidHist[10]))
	}
	m.recordPID(10, "java", PSample{At: now.Add(2 * time.Second), Swapped: 9}) // PID reused
	if len(m.pidHist[10]) != 1 || m.pidHist[10][0].Swapped != 9 {
		t.Errorf("a reused PID must start a new history: %v", m.pidHist[10])
	}
	for i := 0; i < pidHistMax+50; i++ {
		m.recordPID(11, "x", PSample{At: now, Swapped: int64(i)})
	}
	if len(m.pidHist[11]) != pidHistMax {
		t.Errorf("history not capped: %d", len(m.pidHist[11]))
	}
}

func TestProcessChartView(t *testing.T) {
	m := newModel()
	m.w, m.h, m.loading = 120, 50, false
	p := Proc{PID: 7, Name: "gopls"}
	if !strings.Contains(m.processChart(p), "collecting samples") {
		t.Error("expected a placeholder with no history")
	}
	base := time.Now()
	for i := 0; i < 30; i++ {
		m.recordPID(7, "gopls", PSample{At: base.Add(time.Duration(i) * 2 * time.Second), Swapped: int64(300+i*10) << 20, Footprint: 800 << 20, RSS: 500 << 20})
	}
	v := m.processChart(p)
	for _, want := range []string{"over time", "now", "min", "max", "footprint", "resident", "/min"} {
		if !strings.Contains(v, want) {
			t.Errorf("chart lacks %q", want)
		}
	}
}

func TestDetailStaysOnItsProcessWhenListReorders(t *testing.T) {
	m := newModel()
	m.snap = Snapshot{Procs: []Proc{{PID: 1, Name: "big", Swapped: 900}, {PID: 2, Name: "small", Swapped: 100}}}
	m.detail, m.detailPID, m.cursor = true, 2, 0 // cursor row is a different process
	p, ok := m.boundProc()
	if !ok || p.PID != 2 {
		t.Fatalf("bound = %v %v", p.PID, ok)
	}
	if got := m.targets(); len(got) != 1 || got[0].PID != 2 {
		t.Errorf("kill target must be the bound process, got %v", got)
	}
	m.recordPID(2, "small", PSample{At: time.Now(), Swapped: 555})
	if p, _ := m.boundProc(); p.Swapped != 555 {
		t.Errorf("newest sample not used: %d", p.Swapped)
	}
	m.detailPID = 99
	if _, ok := m.boundProc(); ok {
		t.Error("a missing process must not be found")
	}
}
