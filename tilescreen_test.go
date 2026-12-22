package main

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func histModel(w, h int) model {
	m := newModel()
	m.w, m.h, m.loading = w, h, false
	base := time.Now()
	for i := 0; i < 50; i++ {
		out := 0.0
		if i > 25 && i < 40 {
			out = float64(i-25) * 6 * (1 << 20)
		}
		y := Sys{OK: true, At: base.Add(time.Duration(i) * 3 * time.Second), SwapOutBps: out, SwapInBps: out / 4, CPUUser: 20 + float64(i%9)*6, CPUSys: 9, CPUIdle: 50, Load1: 6.5, Cores: 12,
			ReadIOPS: 700, WriteIOPS: float64(200 + i*40), MemTotal: 32 << 30, App: 13800 << 20, Wired: 3800 << 20, Compressor: 5900 << 20, Cached: 7600 << 20, Unused: 350 << 20, FreePct: 69, Level: 1,
			Swap: SwapUsage{Total: 9 << 30, Used: int64(6+i/25) << 30, Encrypted: true}}
		y.MemUsed = y.App + y.Wired + y.Compressor
		m.hist = append(m.hist, y)
		m.sys = y
	}
	m.snap = Snapshot{Swap: m.sys.Swap, Files: []SwapFile{{"/System/Volumes/VM/swapfile0", 1 << 30}}, Total: 10,
		Procs: []Proc{{PID: 1, Name: "gopls", Swapped: 800 << 20}, {PID: 2, Name: "Firefox", Swapped: 900 << 20}}}
	return m
}

func TestStackChart(t *testing.T) {
	rows := stackChart([][]float64{{4, 4}, {6, 0}}, []string{"1", "2"}, 4, 2, 10)
	if len(rows) != 2 {
		t.Fatalf("rows = %d", len(rows))
	}
	p0, p1 := plain(rows[0]), plain(rows[1])
	// sample 0 fills the full height (10/10), sample 1 is 4/10 of 16 eighths = 6 -> bottom row only
	if !strings.HasSuffix(p0, "█") && !strings.HasSuffix(p0, " ") {
		t.Errorf("top row = %q", p0)
	}
	if len([]rune(p1)) != 4 || len([]rune(p0)) != 4 {
		t.Errorf("width wrong: %q %q", p0, p1)
	}
	if !strings.Contains(p1, "█") {
		t.Errorf("bottom row should have bars: %q", p1)
	}
}

func TestSignalRows(t *testing.T) {
	y := Sys{OK: true, Level: 4, SwapOutBps: 60 << 20, FreePct: 8, Swap: SwapUsage{Total: 100, Used: 85}, Cores: 4, Load1: 8}
	got := map[string]int{}
	for _, r := range signalRows(y) {
		got[r.name] = r.level
	}
	want := map[string]int{"kernel memory pressure": 2, "swap fullness": 1, "swap out": 2, "memory available": 2, "load per core": 1, "swap in": 0}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: level %d, want %d", k, got[k], v)
		}
	}
	// the table must agree with the verdict
	if assess(y).Level != 2 {
		t.Error("verdict should be HIGH")
	}
}

func TestTileHitTesting(t *testing.T) {
	// wide: one row of five tiles of width 30 at w=150
	cases := []struct{ x, y, w, want int }{
		{5, 2, 150, 0}, {35, 3, 150, 1}, {65, 7, 150, 2}, {95, 1, 150, 3}, {145, 7, 150, 4},
		{5, 0, 150, -1}, // the title line
		{5, 8, 150, -1}, // below the tiles
		{40, 2, 90, 1},  // narrow: 3 per row
		{40, 9, 90, 4},  // narrow: second row
	}
	for _, c := range cases {
		if got := tileAt(c.x, c.y, c.w); got != c.want {
			t.Errorf("tileAt(%d,%d,w=%d) = %d, want %d", c.x, c.y, c.w, got, c.want)
		}
	}
}

func TestTileKeysAndClicks(t *testing.T) {
	m := histModel(150, 50)
	press := func(k string) {
		var msg tea.KeyMsg
		switch k {
		case "esc":
			msg = tea.KeyMsg{Type: tea.KeyEsc}
		case "right":
			msg = tea.KeyMsg{Type: tea.KeyRight}
		default:
			msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
		}
		nm, _ := m.Update(msg)
		m = nm.(model)
	}
	press("3")
	if m.tile != 2 {
		t.Fatalf("3 -> tile %d", m.tile)
	}
	press("right")
	press("right")
	if m.tile != 4 {
		t.Errorf("right x2 -> %d", m.tile)
	}
	press("right")
	if m.tile != 0 {
		t.Errorf("wraps to %d", m.tile)
	}
	press("x") // must not start a kill while a tile is open
	if m.conf != nil {
		t.Error("keys must not act on processes behind a tile screen")
	}
	press("esc")
	if m.tile != -1 {
		t.Errorf("esc -> %d", m.tile)
	}
	nm, _ := m.Update(tea.MouseMsg{X: 65, Y: 3, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	m = nm.(model)
	if m.tile != 2 {
		t.Errorf("click -> %d", m.tile)
	}
	nm, _ = m.Update(tea.MouseMsg{X: 65, Y: 3, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if nm.(model).tile != -1 {
		t.Error("clicking the open tile should close it")
	}
}

func TestEveryTileScreenRenders(t *testing.T) {
	want := [][]string{
		{"PRESSURE", "signals behind the verdict", "kernel memory pressure", "swap fullness"},
		{"CPU", "user", "system", "load average"},
		{"RAM", "app memory", "wired", "compressed", "cache", "available"},
		{"SWAP", "swap traffic", "biggest holders", "gopls", "swapfile"},
		{"DISK", "reads", "writes", "disk operations per second"},
	}
	for i, ws := range want {
		m := histModel(150, 60)
		m.tile = i
		v := plain(m.View())
		for _, w := range ws {
			if !strings.Contains(v, w) {
				t.Errorf("tile %d lacks %q", i, w)
			}
		}
		if lines := strings.Count(v, "\n") + 1; lines > 60 {
			t.Errorf("tile %d is %d lines on a 60-line screen", i, lines)
		}
	}
}
