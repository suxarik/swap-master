package main

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func send(m model, k tea.KeyMsg) model {
	nm, _ := m.Update(k)
	return nm.(model)
}

func runes(s string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)} }

func TestTabFocusesTilesAndArrowsMove(t *testing.T) {
	m := histModel(150, 50)
	m = send(m, tea.KeyMsg{Type: tea.KeyTab})
	if !m.focus || m.focusTile != 0 {
		t.Fatalf("tab should focus the tiles: focus=%v tile=%d", m.focus, m.focusTile)
	}
	m = send(m, tea.KeyMsg{Type: tea.KeyRight})
	m = send(m, tea.KeyMsg{Type: tea.KeyRight})
	if m.focusTile != 2 {
		t.Errorf("right x2 -> %d", m.focusTile)
	}
	m = send(m, tea.KeyMsg{Type: tea.KeyLeft})
	m = send(m, tea.KeyMsg{Type: tea.KeyLeft})
	m = send(m, tea.KeyMsg{Type: tea.KeyLeft})
	if m.focusTile != 4 {
		t.Errorf("left wraps to %d", m.focusTile)
	}
	cursor := m.cursor
	m = send(m, tea.KeyMsg{Type: tea.KeyDown}) // down opens, it must not move the process list
	if m.tile != 4 || m.cursor != cursor {
		t.Errorf("down: tile=%d cursor %d->%d", m.tile, cursor, m.cursor)
	}
	m = send(m, tea.KeyMsg{Type: tea.KeyRight})
	if m.tile != 0 {
		t.Errorf("inside a screen, right switches tile: %d", m.tile)
	}
	m = send(m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.tile != -1 || !m.focus || m.focusTile != 0 {
		t.Errorf("esc from a screen returns to the tile row: tile=%d focus=%v ft=%d", m.tile, m.focus, m.focusTile)
	}
	m = send(m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.focus {
		t.Error("a second esc returns to the list")
	}
	// back in the list the arrows move the cursor again
	m.snap.Procs = []Proc{{PID: 1, Name: "a", Swapped: 3}, {PID: 2, Name: "b", Swapped: 2}}
	m = send(m, tea.KeyMsg{Type: tea.KeyDown})
	if m.cursor != 1 {
		t.Errorf("list navigation broken after leaving the tiles: cursor %d", m.cursor)
	}
}

func TestEnterOnFocusedTileAndShiftTab(t *testing.T) {
	m := histModel(150, 50)
	m = send(m, tea.KeyMsg{Type: tea.KeyShiftTab})
	if !m.focus {
		t.Fatal("shift+tab also focuses the tiles")
	}
	m = send(m, tea.KeyMsg{Type: tea.KeyTab}) // moves to tile 1
	m = send(m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.tile != 1 {
		t.Errorf("enter opened tile %d, want 1 (CPU)", m.tile)
	}
	v := plain(m.View())
	if !strings.Contains(v, "load average") {
		t.Error("the CPU screen should be showing")
	}
}

func TestFocusedTileIsMarked(t *testing.T) {
	m := histModel(150, 50)
	if strings.ContainsAny(plain(m.tilesView()), "╔║") {
		t.Error("no tile is focused yet")
	}
	m.focus, m.focusTile = true, 2
	if !strings.Contains(plain(m.tilesView()), "╔") {
		t.Error("the focused tile should have a double border")
	}
}

func TestHintBarUsesTheWidth(t *testing.T) {
	for _, w := range []int{120, 150, 170, 200} {
		m := newModel()
		m.w = w
		bar := m.hintBar()
		got := lipgloss.Width(bar)
		if got > w {
			t.Errorf("w=%d: bar overflows (%d)", w, got)
		}
		if got < w-w/6 {
			t.Errorf("w=%d: bar only uses %d columns; space is wasted", w, got)
		}
	}
}

func TestFocusHints(t *testing.T) {
	m := newModel()
	m.w, m.focus = 100, true
	p := plain(m.hintBar())
	for _, want := range []string{"choose tile", "open", "back to list"} {
		if !strings.Contains(p, want) {
			t.Errorf("focus hints lack %q: %q", want, p)
		}
	}
	m.focus = false
	if !strings.Contains(plain(m.hintBar()), "tiles") {
		t.Error("the normal bar should advertise tab for the tiles")
	}
}

func TestEmptySwapKeyFollowsThePlatform(t *testing.T) {
	m := histModel(150, 50)
	m = send(m, runes("S"))
	if canCleanSwap {
		if m.conf == nil || m.conf.action != "emptyswap" {
			t.Fatal("S should ask to confirm emptying swap")
		}
		if v := plain(m.View()); !strings.Contains(v, emptySwapTitle) {
			t.Errorf("confirmation lacks its title: %q", emptySwapTitle)
		}
		m = send(m, runes("n"))
		if m.conf != nil {
			t.Error("any other key cancels")
		}
		return
	}
	if m.conf != nil || !m.statusBad || !strings.Contains(m.status, "cannot empty swap") {
		t.Errorf("unsupported platforms explain themselves: conf=%v status=%q", m.conf, m.status)
	}
}
