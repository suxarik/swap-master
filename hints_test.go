package main

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func plain(s string) string {
	var b strings.Builder
	in := false
	for _, r := range s {
		switch {
		case r == '\x1b':
			in = true
		case in && r == 'm':
			in = false
		case !in:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func TestHintBarIsOneRowAndKeepsEssentials(t *testing.T) {
	for _, w := range []int{220, 160, 140, 110, 90, 70, 50, 38} {
		m := newModel()
		m.w = w
		bar := m.hintBar()
		if strings.Contains(bar, "\n") {
			t.Errorf("w=%d: bar wraps onto several lines", w)
		}
		if lipgloss.Width(bar) > w {
			t.Errorf("w=%d: bar is %d columns wide", w, lipgloss.Width(bar))
		}
		if w >= 70 {
			p := plain(bar)
			for _, want := range []string{"move", "details", "terminate", "quit", "help"} {
				if !strings.Contains(p, want) {
					t.Errorf("w=%d: essential %q dropped: %q", w, want, p)
				}
			}
		}
	}
}

func TestHintBarDropsLeastImportantFirst(t *testing.T) {
	m := newModel()
	m.w = 230
	wide := plain(m.hintBar())
	for _, want := range []string{"purge cache", "subtree", "fold all"} {
		if !strings.Contains(wide, want) {
			t.Errorf("a wide terminal should show %q", want)
		}
	}
	m.w = 75
	narrow := plain(m.hintBar())
	if strings.Contains(narrow, "subtree") || strings.Contains(narrow, "fold all") {
		t.Errorf("optional hints should go first: %q", narrow)
	}
	if !strings.Contains(narrow, "details") || !strings.Contains(narrow, "terminate") {
		t.Errorf("core hints must stay: %q", narrow)
	}
}

func TestHelpScreen(t *testing.T) {
	m := newModel()
	m.w, m.h, m.loading = 150, 40, false
	m.help = true
	v := plain(m.View())
	for _, want := range []string{"Move", "Find", "Free memory", "Flame view", "SIGKILL", "any key"} {
		if !strings.Contains(v, want) {
			t.Errorf("help lacks %q", want)
		}
	}
	nm, _ := m.key(keyRune('x')) // any key closes, and must not start a kill
	if nm.(model).help || nm.(model).conf != nil {
		t.Error("help should close without acting on the key")
	}
}

func keyRune(r rune) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}} }
