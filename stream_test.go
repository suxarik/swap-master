package main

import (
	"strings"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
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
	if len(live) != 1 || !live[10].Pending || live[10].Swapped != 900 {
		t.Errorf("a refresh lists only holders, with the old value until re-measured: %+v", live)
	}
	if _, ok := live[11]; ok {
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
	collect = func(root bool, _ scanOpts, emit func(scanEvent)) error {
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
	next := m.beginScan(false)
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
	collect = func(root bool, _ scanOpts, emit func(scanEvent)) error {
		emit(scanEvent{All: map[int]Proc{30: {PID: 30, Name: "big", RSS: 900 << 20}}})
		<-gate
		return nil
	}
	defer close(gate)
	m := newModel()
	m.w, m.h, m.loading = 150, 40, false
	m.snap.Procs = []Proc{{PID: 30, Name: "big", Swapped: 777 << 20}}
	next := m.beginScan(false)
	for i := 0; next != nil && i < 6 && len(m.snap.All) == 0; i++ {
		nm, c := m.Update(next())
		m, next = nm.(model), c
	}
	if len(m.snap.Procs) != 1 || m.snap.Procs[0].Swapped != 777<<20 || !m.snap.Procs[0].Pending {
		t.Errorf("the previous value should stay (as pending) during a refresh: %+v", m.snap.Procs)
	}
	if m.beginScan(false) != nil {
		t.Error("a second scan must not start while one is running")
	}
}

// The process list must keep up with the machine: after a scan finishes another one is
// scheduled by itself, and what it finds replaces the old list (a stopped app disappears).
func TestListRefreshesByItself(t *testing.T) {
	old, oldNo, oldEvery := collect, noRescan, rescanEvery
	defer func() { collect, noRescan, rescanEvery = old, oldNo, oldEvery }()
	noRescan, rescanEvery = false, 0
	var mu sync.Mutex
	var opts []scanOpts
	round := 0
	collect = func(root bool, o scanOpts, emit func(scanEvent)) error {
		mu.Lock()
		opts = append(opts, o)
		round++
		r := round
		mu.Unlock()
		hog := Proc{PID: 30, Name: "hog", RSS: 900 << 20, Swapped: 800 << 20}
		quiet := Proc{PID: 31, Name: "quiet", RSS: 10 << 20, Swapped: 5 << 20}
		if r == 1 {
			emit(scanEvent{All: map[int]Proc{30: hog, 31: quiet}, Total: 2})
			emit(scanEvent{Measured: []Proc{hog, quiet}, Done: 2})
			return nil
		}
		// the hog has been stopped since the first scan
		emit(scanEvent{All: map[int]Proc{31: quiet}, Total: 1})
		emit(scanEvent{Measured: []Proc{quiet}, Done: 1})
		return nil
	}
	m := newModel()
	m.w, m.h = 150, 40
	next := m.beginScan(false)
	var tick tea.Cmd
	for i := 0; next != nil && i < 50 && m.scanning; i++ {
		nm, c := m.Update(next())
		m, next = nm.(model), c
		tick = c // after the final event this is the armed refresh timer (not run here)
	}
	if tick == nil || len(m.snap.Procs) != 2 || m.loading {
		t.Fatalf("the first scan should finish and arm a refresh (loading=%v, rows=%d)", m.loading, len(m.snap.Procs))
	}
	// fire the timer that the finished scan armed
	nm, c := m.Update(rescanTick{gen: m.rescanGen})
	m = nm.(model)
	if !m.scanning || c == nil {
		t.Fatal("the refresh timer should start a scan")
	}
	next = c
	for i := 0; next != nil && i < 50 && m.scanning; i++ {
		nm, c := m.Update(next())
		m, next = nm.(model), c
	}
	mu.Lock()
	if len(opts) != 2 || !opts[1].Light || !opts[1].Known[30] || !opts[1].Known[31] {
		t.Errorf("a refresh is light and knows the holders: %+v", opts)
	}
	mu.Unlock()
	if len(m.snap.Procs) != 1 || m.snap.Procs[0].Name != "quiet" {
		t.Errorf("the stopped app should be gone after the refresh: %+v", m.snap.Procs)
	}
	if !strings.Contains(plain(m.View()), "updated") {
		t.Error("the summary should say how fresh the list is")
	}
	// a timer armed by an older scan must not start another one
	if _, c := m.Update(rescanTick{gen: m.rescanGen - 1}); c != nil {
		t.Error("a stale timer should be ignored")
	}
}

func TestRescanPauseAdaptsToScanCost(t *testing.T) {
	old := rescanEvery
	defer func() { rescanEvery = old }()
	rescanEvery = 0
	floor := rescanMinSec * time.Second
	if got := rescanPause(10 * time.Millisecond); got != floor {
		t.Errorf("a cheap scan waits the minimum, got %v", got)
	}
	if got := rescanPause(30 * time.Second); got != 2*time.Minute {
		t.Errorf("a slow scan backs off to the cap, got %v", got)
	}
	rescanEvery = 7 * time.Second
	if got := rescanPause(30 * time.Second); got != 7*time.Second {
		t.Errorf("--rescan wins, got %v", got)
	}
}

func TestCursorFollowsItsProcessWhenTheListReorders(t *testing.T) {
	m := newModel()
	m.w, m.h, m.mode, m.loading = 150, 40, modeFlat, false
	m.snap.Procs = []Proc{{PID: 1, Name: "a", Swapped: 900}, {PID: 2, Name: "b", Swapped: 500}, {PID: 3, Name: "c", Swapped: 100}}
	m.cursor = 2 // on c
	key := m.cursorKey()
	m.snap.Procs = []Proc{{PID: 3, Name: "c", Swapped: 950}, {PID: 1, Name: "a", Swapped: 900}, {PID: 2, Name: "b", Swapped: 500}}
	m.followCursor(key)
	if m.cursor != 0 || m.rows()[m.cursor].Proc.PID != 3 {
		t.Errorf("the cursor should stay on pid 3, now row %d", m.cursor)
	}
}
