package main

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

type hint struct {
	key, desc string
	danger    bool
	sep       bool // draw a group separator before this hint
}

var (
	chipKey    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("0")).Background(lipgloss.Color("39")).Padding(0, 1)
	chipDanger = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("15")).Background(lipgloss.Color("160")).Padding(0, 1)
	chipDesc   = lipgloss.NewStyle().Foreground(lipgloss.Color("250"))
	chipSep    = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
)

func renderHint(h hint) string {
	st := chipKey
	if h.danger {
		st = chipDanger
	}
	return st.Render(h.key) + chipDesc.Render(" "+h.desc)
}

// flow lays hints out left to right and wraps them onto new lines at the width,
// so nothing is ever cut off in a narrow terminal.
func flow(hints []hint, width int) string {
	var lines []string
	var cur string
	curW := 0
	for _, h := range hints {
		item := renderHint(h)
		w := lipgloss.Width(item)
		gap := "  "
		if h.sep && cur != "" {
			gap = " " + chipSep.Render("│") + " "
		}
		if cur != "" && curW+lipgloss.Width(gap)+w > width {
			lines = append(lines, cur)
			cur, curW = "", 0
		}
		if cur != "" {
			cur += gap
			curW += lipgloss.Width(gap)
		}
		cur += item
		curW += w
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	return strings.Join(lines, "\n\n") // blank line between rows so they do not merge
}

// hintBar returns the footer hints for what the user can do right now.
func (m model) hintBar() string {
	var hs []hint
	switch {
	case m.conf != nil:
		if m.conf.worst == riskCritical {
			hs = []hint{{key: "yes ⏎", desc: "type it to confirm", danger: true}, {key: "esc", desc: "cancel", sep: true}}
		} else {
			hs = []hint{{key: "y", desc: "yes, do it", danger: true}, {key: "any other key", desc: "cancel", sep: true}}
		}
	case m.searching:
		hs = []hint{{key: "type", desc: "jump to match"}, {key: "enter", desc: "keep"}, {key: "esc", desc: "cancel"}}
	case m.filtering:
		hs = []hint{{key: "type", desc: "filter the list"}, {key: "enter", desc: "keep filter"}, {key: "esc", desc: "clear"}}
	case m.detail:
		hs = []hint{{key: "esc", desc: "back"}, {key: "x", desc: "terminate (TERM)", danger: true, sep: true}, {key: "X", desc: "force kill (KILL)", danger: true}, {key: "q", desc: "back"}}
	case m.mode == modeFlame:
		hs = []hint{
			{key: "↓", desc: "child"}, {key: "↑", desc: "parent"}, {key: "←→", desc: "neighbour"},
			{key: "enter", desc: "zoom in", sep: true}, {key: "esc", desc: "zoom out"},
			{key: "t", desc: "view"}, {key: "f", desc: "filter"}, {key: "r", desc: "refresh"},
			{key: "x", desc: "terminate", danger: true, sep: true}, {key: "X", desc: "force kill", danger: true},
			{key: "q", desc: "quit", sep: true},
		}
	default:
		hs = []hint{
			{key: "↑↓", desc: "move"}, {key: "←→", desc: "fold"}, {key: "[ ]", desc: "fold all"}, {key: "t", desc: "view"}, {key: "s", desc: "sort"},
			{key: "/", desc: "search", sep: true}, {key: "f", desc: "filter"},
			{key: "space", desc: "select", sep: true}, {key: "c", desc: "subtree"}, {key: "a", desc: "all"}, {key: "u", desc: "none"},
			{key: "enter", desc: "details", sep: true}, {key: "r", desc: "refresh"},
			{key: "x", desc: "terminate", danger: true, sep: true}, {key: "X", desc: "force kill", danger: true}, {key: "p", desc: "purge cache", danger: true},
			{key: "q", desc: "quit", sep: true},
		}
	}
	if m.search != "" && !m.searching && !m.detail && m.conf == nil {
		hs = append([]hint{{key: "n N", desc: "next / prev match"}, {key: "esc", desc: "clear search"}}, hs...)
	}
	return flow(hs, m.w)
}
