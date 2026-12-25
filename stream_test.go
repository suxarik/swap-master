package main

import (
	"fmt"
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
	if len(opts) != 2 || !opts[1].Light || !opts[1].Only[30] || !opts[1].Only[31] {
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
	if got := rescanPause(time.Minute); got != 2*time.Minute {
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

// A small refresh measures a few processes. The rest of the list must stay as it was,
// not shrink to the few that were looked at (that made the whole list jump).
func TestSmallRefreshKeepsTheOtherHolders(t *testing.T) {
	prev := []Proc{{PID: 1, Name: "a", Swapped: 900}, {PID: 2, Name: "b", Swapped: 500}, {PID: 3, Name: "c", Swapped: 100}}
	acc := newAcc(prev)
	acc.light = true
	acc.apply(scanEvent{All: map[int]Proc{1: {PID: 1, Name: "a"}, 2: {PID: 2, Name: "b"}, 4: {PID: 4, Name: "new"}}}) // 3 exited
	acc.apply(scanEvent{Measured: []Proc{{PID: 1, Name: "a", Swapped: 300}, {PID: 4, Name: "new", Swapped: 800}}, Done: 2})
	got := map[int]int64{}
	for _, p := range acc.final() {
		got[p.PID] = p.Swapped
		if p.Pending {
			t.Errorf("pid %d should not be marked pending", p.PID)
		}
	}
	want := map[int]int64{1: 300, 2: 500, 4: 800} // 1 updated, 2 kept as it was, 4 found, 3 gone
	if len(got) != 3 || got[1] != 300 || got[2] != 500 || got[4] != 800 {
		t.Errorf("got %v, want %v", got, want)
	}
	if !acc.fresh[1] || acc.fresh[2] {
		t.Errorf("only measured processes count as fresh: %v", acc.fresh)
	}
	// a full scan, by contrast, reports only what it measured
	full := newAcc(prev)
	full.apply(scanEvent{All: map[int]Proc{1: {PID: 1, Name: "a"}, 2: {PID: 2, Name: "b"}}})
	full.apply(scanEvent{Measured: []Proc{{PID: 1, Name: "a", Swapped: 300}}})
	if f := full.final(); len(f) != 1 || f[0].PID != 1 {
		t.Errorf("a full scan lists what it measured: %+v", f)
	}
}

func TestPickWindowRotatesAndWatchesNewcomers(t *testing.T) {
	var procs []Proc
	all := map[int]Proc{}
	for i := 1; i <= 60; i++ { // 60 holders, pid 1 the biggest
		p := Proc{PID: i, Name: "p", Swapped: int64(1000 - i), RSS: 10}
		procs = append(procs, p)
		all[i] = p
	}
	all[99] = Proc{PID: 99, Name: "hungry", RSS: 5 << 30} // running, never seen as a holder
	s := Snapshot{Procs: procs, All: all}
	seen := map[int]bool{}
	for tick := 0; tick < 40; tick++ {
		w := pickWindow(s, 0, tick)
		if len(w) > 5 {
			t.Fatalf("a small refresh must stay small, got %d pids", len(w))
		}
		if !w[99] {
			t.Fatalf("the biggest non-holder is checked every round (tick %d): %v", tick, w)
		}
		for pid := range w {
			seen[pid] = true
		}
	}
	for pid := 1; pid <= 25; pid++ {
		if !seen[pid] {
			t.Errorf("top holder %d never refreshed", pid)
		}
	}
	if !seen[60] || !seen[40] {
		t.Error("the small holders should come round too")
	}
	if w := pickWindow(s, 33, 0); !w[33] {
		t.Error("the process under the cursor is always refreshed")
	}
}

// The first event of every scan carries only the swap totals, before the process table
// exists. It must not blank the list: that flashed the whole screen on each refresh and
// threw the cursor back to the top.
func TestRefreshDoesNotBlankTheListOrMoveTheCursor(t *testing.T) {
	old := collect
	gate := make(chan struct{})
	var chans []<-chan scanEvent
	defer func() { // let every scan finish before the collector is put back
		close(gate)
		for _, ch := range chans {
			for range ch {
			}
		}
		collect = old
	}()
	collect = func(root bool, _ scanOpts, emit func(scanEvent)) error {
		<-gate // the process table has not arrived yet
		return nil
	}
	m := newModel()
	m.w, m.h, m.mode, m.loading, m.measured = 150, 40, modeFlat, false, true
	for i := 1; i <= 8; i++ {
		m.snap.Procs = append(m.snap.Procs, Proc{PID: i, Name: "p", Swapped: int64(1000 - i)})
		m.snap.All = map[int]Proc{}
	}
	m.cursor = 5
	for _, light := range []bool{true, false} {
		next := m.beginScan(light)
		chans = append(chans, m.scanCh)
		nm, _ := m.Update(next()) // the swap-totals event
		m = nm.(model)
		if len(m.snap.Procs) != 8 || m.cursor != 5 {
			t.Fatalf("light=%v: list %d rows, cursor %d; want 8 rows, cursor 5", light, len(m.snap.Procs), m.cursor)
		}
		m.scanning = false
	}
}

// If the scan cannot list processes at all, the old list stays.
func TestFailedScanKeepsTheOldList(t *testing.T) {
	old := collect
	defer func() { collect = old }()
	collect = func(root bool, _ scanOpts, emit func(scanEvent)) error { return fmt.Errorf("ps: boom") }
	m := newModel()
	m.w, m.h, m.mode, m.loading, m.measured = 150, 40, modeFlat, false, true
	m.snap.Procs = []Proc{{PID: 1, Name: "p", Swapped: 5}, {PID: 2, Name: "q", Swapped: 4}}
	m.cursor = 1
	next := m.beginScan(false)
	for i := 0; next != nil && i < 10 && m.scanning; i++ {
		nm, c := m.Update(next())
		m, next = nm.(model), c
	}
	if len(m.snap.Procs) != 2 || m.cursor != 1 {
		t.Errorf("a failed scan must not wipe the list: %d rows, cursor %d", len(m.snap.Procs), m.cursor)
	}
}

func TestFlameSelectionFollowsItsBlockWhenSizesChange(t *testing.T) {
	m := newModel()
	m.w, m.h, m.mode, m.loading = 150, 40, modeFlame, false
	m.snap.Procs = []Proc{
		{PID: 1, App: "Alpha", Name: "a", Swapped: 900}, {PID: 2, App: "Beta", Name: "b", Swapped: 500}, {PID: 3, App: "Gamma", Name: "c", Swapped: 100}}
	m.flSel = []int{2} // Gamma
	z, s := m.flameMark()
	m.snap.Procs = []Proc{
		{PID: 1, App: "Alpha", Name: "a", Swapped: 900}, {PID: 2, App: "Beta", Name: "b", Swapped: 500}, {PID: 3, App: "Gamma", Name: "c", Swapped: 950}}
	m.flameRestore(z, s)
	if len(m.flSel) != 1 || m.flSel[0] != 0 {
		t.Errorf("the selection should follow Gamma to its new place, got %v", m.flSel)
	}
	// the selected app is gone: the selection falls back instead of pointing at a stranger
	m.snap.Procs = m.snap.Procs[:2]
	m.flameRestore(z, s)
	if len(m.flSel) != 0 {
		t.Errorf("a vanished block should clear the selection, got %v", m.flSel)
	}
}

// A collapsed parent stands for everything under it: its SWAPPED and FOOTPRINT must add
// up the hidden children, not show the parent alone.
func TestCollapsedParentAccumulatesItsSubtree(t *testing.T) {
	m := newModel()
	m.w, m.h, m.loading, m.measured, m.mode = 150, 30, false, true, modeTree
	m.snap = Snapshot{All: map[int]Proc{}}
	for _, p := range []Proc{
		{PID: 100, PPID: 1, Name: "Browser", User: "me", Swapped: 100 << 20, Footprint: 300 << 20},
		{PID: 101, PPID: 100, Name: "Renderer", User: "me", Swapped: 800 << 20, Footprint: 900 << 20},
		{PID: 102, PPID: 101, Name: "Worker", User: "me", Swapped: 300 << 20, Footprint: 400 << 20}} {
		m.snap.Procs = append(m.snap.Procs, p)
		m.snap.All[p.PID] = p
	}
	row := func(pid int) Row {
		for _, r := range m.rows() {
			if r.Proc != nil && r.Proc.PID == pid {
				return r
			}
		}
		t.Fatalf("pid %d not listed", pid)
		return Row{}
	}
	own, tot, fp := m.cells(row(100)) // expanded: its own values
	if own != "100.0 MiB" || tot != "1.2 GiB" || fp != "300.0 MiB" {
		t.Errorf("expanded parent: %s %s %s", own, tot, fp)
	}
	m.closed["p100"] = true
	own, tot, fp = m.cells(row(100)) // collapsed: the whole subtree
	if own != "1.2 GiB" || tot != "1.2 GiB" || fp != "1.6 GiB" {
		t.Errorf("collapsed parent should add up its subtree: swapped=%s total=%s footprint=%s", own, tot, fp)
	}
	delete(m.closed, "p100")
	m.closed["p101"] = true // a collapsed middle node adds only what is under it
	if own, _, fp = m.cells(row(101)); own != "1.1 GiB" || fp != "1.3 GiB" {
		t.Errorf("collapsed middle node: swapped=%s footprint=%s", own, fp)
	}
	if own, _, _ = m.cells(row(100)); own != "100.0 MiB" {
		t.Errorf("an expanded parent above a collapsed child keeps its own value: %s", own)
	}
	if v := plain(m.View()); !strings.Contains(v, "Renderer (+1)") {
		t.Errorf("the collapsed marker should stay:\n%s", v)
	}
}
