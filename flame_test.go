package main

import (
	"strings"
	"testing"
)

func testSnap() Snapshot {
	mk := func(pid int, name, app string, cats ...Cat) Proc {
		var sw int64
		for _, c := range cats {
			sw += c.Swapped
		}
		return Proc{PID: pid, Name: name, App: app, User: "me", Path: "/Applications/" + app + ".app/x", Swapped: sw, Cats: cats}
	}
	return Snapshot{Procs: []Proc{
		mk(1, "firefox", "Firefox", Cat{"MALLOC", 900 << 20}, Cat{"__DATA", 300 << 20}),
		mk(2, "plugin-container", "Firefox", Cat{"MALLOC", 600 << 20}),
		mk(3, "gopls", "gopls", Cat{"MALLOC", 500 << 20}, Cat{"Stack", 20 << 20}),
		mk(4, "tiny", "tiny", Cat{"MALLOC", 1 << 20}),
	}}
}

func TestBuildFlame(t *testing.T) {
	root := buildFlame(testSnap(), "")
	if len(root.kids) != 3 || root.kids[0].label != "Firefox" {
		t.Fatalf("apps = %v", len(root.kids))
	}
	var sum int64
	for _, k := range root.kids {
		sum += k.val
	}
	if sum != root.val {
		t.Errorf("app widths %d != root %d", sum, root.val)
	}
	if got := root.at([]int{0, 0, 0}); got == nil || got.kind != "category" {
		t.Errorf("path 0/0/0 = %v", got)
	}
	if got := len(root.at([]int{0}).procs); got != 2 {
		t.Errorf("firefox procs = %d", got)
	}
}

func TestLayoutWidths(t *testing.T) {
	root := buildFlame(testSnap(), "")
	levels := make([][]seg, flameLevels)
	layout(root, 0, 0, 100, nil, &levels)
	if len(levels[0]) != 1 || levels[0][0].w != 100 {
		t.Fatal("root should span the width")
	}
	total := 0
	for _, s := range levels[1] {
		total += s.w
	}
	if total < 98 || total > 100 {
		t.Errorf("app level covers %d cols", total)
	}
	// a block's children never exceed its width
	for _, s := range levels[2] {
		if s.x+s.w > 100 {
			t.Errorf("block overflows: %+v", s)
		}
	}
}

func TestFlameNavigation(t *testing.T) {
	m := newModel()
	m.w, m.h, m.loading, m.mode = 120, 40, false, modeFlame
	m.snap = testSnap()
	keys := func(ks ...string) {
		for _, k := range ks {
			m.flameKey(k)
		}
	}
	keys("down") // select first app
	if len(m.flSel) != 1 {
		t.Fatalf("sel = %v", m.flSel)
	}
	keys("right", "right")
	if m.flSel[0] != 2 {
		t.Errorf("right x2 -> %v", m.flSel)
	}
	keys("right") // already last: stays
	if m.flSel[0] != 2 {
		t.Errorf("moved past the end: %v", m.flSel)
	}
	keys("left", "left", "down", "down")
	if len(m.flSel) != 3 {
		t.Fatalf("descend -> %v", m.flSel)
	}
	if got := m.flameTargets(); len(got) != 0 {
		t.Errorf("a category must not be killable, got %d", len(got))
	}
	keys("up")
	if got := m.flameTargets(); len(got) != 1 || got[0].PID != 1 {
		t.Errorf("process targets = %v", got)
	}
	keys("up", "enter") // zoom into Firefox
	if len(m.flZoom) != 1 || len(m.flSel) != 0 {
		t.Errorf("zoom = %v sel = %v", m.flZoom, m.flSel)
	}
	keys("esc")
	if len(m.flZoom) != 0 {
		t.Errorf("zoom out failed: %v", m.flZoom)
	}
	v := m.View()
	for _, want := range []string{"flame view", "Firefox", "gopls"} {
		if !strings.Contains(v, want) {
			t.Errorf("view lacks %q", want)
		}
	}
}
