package main

import (
	"strings"
	"testing"
)

func TestScanAccStaleValuesAndFinal(t *testing.T) {
	prev := []Proc{{PID: 10, Name: "big", Swapped: 900, Footprint: 5}, {PID: 11, Name: "other", Swapped: 50}}
	acc := newAcc(prev)
	acc.apply(scanEvent{All: map[int]Proc{
		10: {PID: 10, Name: "big", RSS: 100}, 11: {PID: 11, Name: "reused", RSS: 80}, 12: {PID: 12, Name: "new", RSS: 70}}})
	live := map[int]Proc{}
	for _, p := range acc.live() {
		live[p.PID] = p
	}
	if len(live) != 3 || !live[10].Pending || live[10].Swapped != 900 {
		t.Errorf("a process seen before keeps its old value until re-measured: %+v", live[10])
	}
	if live[11].Swapped != 0 {
		t.Errorf("a reused PID (different name) must not inherit the old value: %+v", live[11])
	}
	acc.apply(scanEvent{Total: 3})
	acc.apply(scanEvent{Measured: []Proc{{PID: 10, Name: "big", Swapped: 400}, {PID: 12, Name: "new", Swapped: 0}}, Done: 2})
	if acc.total != 3 || acc.done != 2 {
		t.Errorf("progress %d/%d", acc.done, acc.total)
	}
	fin := acc.final()
	if len(fin) != 1 || fin[0].PID != 10 || fin[0].Swapped != 400 || fin[0].Pending {
		t.Errorf("final must list only measured swap holders: %+v", fin)
	}
	s := acc.snapshot(true)
	if len(s.All) != 3 || s.Total != 3 {
		t.Errorf("the process table stays complete for parent chains: %d", len(s.All))
	}
}

func TestStreamingScanDrawsBeforeItFinishes(t *testing.T) {
	old := collect
	defer func() { collect = old }()
	release := make(chan struct{})
	collect = func(root bool, emit func(scanEvent)) error {
		emit(scanEvent{All: map[int]Proc{
			1:  {PID: 1, Name: "launchd", RSS: 5 << 20},
			20: {PID: 20, PPID: 1, Name: "small", RSS: 10 << 20, User: "me"},
			30: {PID: 30, PPID: 1, Name: "big", RSS: 900 << 20, User: "me"}}})
		emit(scanEvent{Total: 3})
		<-release // the slow part: footprint measuring under load
		emit(scanEvent{Measured: []Proc{{PID: 30, PPID: 1, Name: "big", RSS: 900 << 20, User: "me", Swapped: 500 << 20}}, Done: 1})
		emit(scanEvent{Measured: []Proc{{PID: 20, PPID: 1, Name: "small", RSS: 10 << 20, User: "me"}}, Done: 2})
		return nil
	}
	m := newModel()
	m.w, m.h = 150, 40
	next := m.beginScan()
	pump := func(stop func() bool) {
		for next != nil && !stop() {
			nm, c := m.Update(next())
			m, next = nm.(model), c
		}
	}

	// before anything is measured the list is already there, biggest first, marked as pending
	pump(func() bool { return len(m.snap.All) == 3 && m.scanTotal == 3 })
	if !m.loading || len(m.snap.Procs) != 3 {
		t.Fatalf("expected the whole process table while scanning, got %d rows (loading=%v)", len(m.snap.Procs), m.loading)
	}
	rows := m.rows()
	var names []string
	for _, r := range rows {
		names = append(names, r.Label)
	}
	v := plain(m.View())
	if !strings.Contains(v, "measuring swap") || !strings.Contains(v, "…") || !strings.Contains(v, "big") {
		t.Errorf("progress and pending markers missing:\n%s", v)
	}
	if strings.Index(v, "big") > strings.Index(v, "small") {
		t.Errorf("unmeasured rows should be ordered by size: %v", names)
	}

	// ...and once the measurements arrive only the swap holders remain
	close(release)
	pump(func() bool { return !m.loading })
	if m.loading || len(m.snap.Procs) != 1 || m.snap.Procs[0].Name != "big" || m.snap.Procs[0].Pending {
		t.Errorf("after the scan only the holders should remain: %+v", m.snap.Procs)
	}
	if h := m.pidHist[30]; len(h) != 1 {
		t.Errorf("history should be recorded at the end of the scan: %v", h)
	}
	if strings.Contains(plain(m.View()), "measuring swap") {
		t.Error("the progress line should be gone")
	}
}

func TestRefreshKeepsTheOldListVisible(t *testing.T) {
	old := collect
	defer func() { collect = old }()
	gate := make(chan struct{})
	collect = func(root bool, emit func(scanEvent)) error {
		emit(scanEvent{All: map[int]Proc{30: {PID: 30, Name: "big", RSS: 900 << 20}}})
		<-gate
		return nil
	}
	defer close(gate)
	m := newModel()
	m.w, m.h, m.loading = 150, 40, false
	m.snap.Procs = []Proc{{PID: 30, Name: "big", Swapped: 777 << 20}}
	next := m.beginScan()
	for i := 0; next != nil && i < 6 && len(m.snap.All) == 0; i++ {
		nm, c := m.Update(next())
		m, next = nm.(model), c
	}
	if len(m.snap.Procs) != 1 || m.snap.Procs[0].Swapped != 777<<20 || !m.snap.Procs[0].Pending {
		t.Errorf("the previous value should stay (as pending) during a refresh: %+v", m.snap.Procs)
	}
	if m.beginScan() != nil {
		t.Error("a second scan must not start while one is running")
	}
}
