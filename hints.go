package main

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// hint is one key chip. prio says how essential it is when the terminal is too
// narrow: 1 (or 0) is never dropped, larger numbers are dropped first.
type hint struct {
	key, desc string
	danger    bool
	sep       bool // draw a group separator before this hint
	prio      int
}

func (h hint) priority() int {
	if h.prio == 0 {
		return 1
	}
	return h.prio
}

var (
	chipKey    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("0")).Background(lipgloss.Color("39")).Padding(0, 1)
	chipDanger = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("15")).Background(lipgloss.Color("160")).Padding(0, 1)
	chipDesc   = lipgloss.NewStyle().Foreground(lipgloss.Color("250"))
	chipSep    = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))

	// tight chips: same colours, no side padding, for narrow terminals
	tightKey    = chipKey.Padding(0)
	tightDanger = chipDanger.Padding(0)
)

type hintStyle int

const (
	styleFull    hintStyle = iota // padded chips, roomy gaps
	styleCompact                  // padded chips, one-space gaps
	styleTight                    // unpadded chips, one-space gaps
	styleKeys                     // keys only
)

func renderHint(h hint, st hintStyle) string {
	chip := chipKey
	if h.danger {
		chip = chipDanger
	}
	if st >= styleTight {
		chip = tightKey
		if h.danger {
			chip = tightDanger
		}
	}
	if st == styleKeys {
		return chip.Render(h.key)
	}
	return chip.Render(h.key) + chipDesc.Render(" "+h.desc)
}

// gapParts returns the plain spacing around one gap: spaces before the divider,
// whether it draws a divider, and spaces after (or all the spaces for a plain gap).
func gapParts(st hintStyle, sep bool) (before int, divider bool, after int) {
	switch {
	case st == styleFull && sep:
		return 1, true, 1
	case st == styleFull:
		return 2, false, 0
	case sep:
		return 0, true, 0
	}
	return 1, false, 0
}

// joinHints lays the hints out; extra[i] adds spaces to the gap before hint i so a
// short row can be stretched across the whole width (nil means no stretching).
func joinHints(hs []hint, st hintStyle, extra []int) string {
	var b strings.Builder
	for i, h := range hs {
		if i > 0 {
			e := 0
			if i < len(extra) {
				e = extra[i]
			}
			before, div, after := gapParts(st, h.sep)
			if div {
				b.WriteString(strings.Repeat(" ", before+e/2) + chipSep.Render("│") + strings.Repeat(" ", after+e-e/2))
			} else {
				b.WriteString(strings.Repeat(" ", before+e))
			}
		}
		b.WriteString(renderHint(h, st))
	}
	return b.String()
}

// justify stretches a row that fits with room to spare. Spare columns are handed out
// one at a time, group dividers getting two for every one a plain gap gets, until the
// row is full or every gap reached its cap, so the bar uses the screen instead of
// hugging the left edge.
func justify(hs []hint, st hintStyle, width int) string {
	spare := width - lipgloss.Width(joinHints(hs, st, nil))
	extra := make([]int, len(hs))
	const capSep, capNorm = 12, 3
	for spare > 0 {
		gave := false
		for pass := 0; pass < 3 && spare > 0; pass++ {
			for i := 1; i < len(hs) && spare > 0; i++ {
				switch {
				case hs[i].sep && extra[i] < capSep:
					extra[i]++
					spare--
					gave = true
				case !hs[i].sep && pass == 0 && extra[i] < capNorm:
					extra[i]++
					spare--
					gave = true
				}
			}
		}
		if !gave {
			break
		}
	}
	return joinHints(hs, st, extra)
}

// fitRow puts the hints on ONE line and uses the width it is given. It picks the
// roomiest style that shows every hint (padded chips, then compact, then tight) and
// stretches it to fill the row. Only when even tight chips overflow are the least
// important hints dropped (the "? help" chip says there is more), then descriptions.
func fitRow(hs []hint, width int) string {
	fits := func(items []hint, st hintStyle) bool { return lipgloss.Width(joinHints(items, st, nil)) <= width }
	for _, st := range []hintStyle{styleFull, styleCompact, styleTight} {
		if fits(hs, st) {
			return justify(hs, st, width)
		}
	}
	items := append([]hint(nil), hs...)
	for !fits(items, styleTight) {
		best, bp := -1, 1
		for i, h := range items {
			if p := h.priority(); p >= bp && p > 1 {
				best, bp = i, p
			}
		}
		if best < 0 {
			break // only essentials are left
		}
		if items[best].sep && best+1 < len(items) {
			items[best+1].sep = true // keep the group divider
		}
		items = append(items[:best], items[best+1:]...)
	}
	st := styleTight
	if !fits(items, st) {
		st = styleKeys
	}
	// with the least important hints gone there may be room to spare again
	return lipgloss.NewStyle().MaxWidth(width).Render(justify(items, st, width))
}

// hintBar returns the one-line footer for what the user can do right now.
func (m model) hintBar() string {
	var hs []hint
	switch {
	case m.help:
		hs = []hint{{key: "any key", desc: "close help"}}
	case m.focus && m.tile < 0 && !m.help && m.conf == nil:
		hs = []hint{{key: "←→", desc: "choose tile"}, {key: "enter", desc: "open"}, {key: "1-5", desc: "jump", prio: 3}, {key: "esc", desc: "back to list"}, {key: "?", desc: "help", sep: true, prio: 2}, {key: "q", desc: "quit"}}
	case m.tile >= 0:
		hs = []hint{{key: "esc", desc: "back"}, {key: "←→", desc: "next tile", prio: 2}, {key: "1-5", desc: "jump to tile", prio: 3}, {key: "click", desc: "tile", prio: 4}}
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
		hs = []hint{{key: "esc", desc: "back"}, {key: "x", desc: "terminate", danger: true, sep: true}, {key: "X", desc: "force kill", danger: true, prio: 2}, {key: "?", desc: "help", sep: true}}
	case m.mode == modeFlame:
		hs = []hint{
			{key: "↓", desc: "child"}, {key: "↑", desc: "parent"}, {key: "←→", desc: "neighbour", prio: 2},
			{key: "enter", desc: "zoom in", sep: true}, {key: "esc", desc: "zoom out", prio: 2},
			{key: "t", desc: "view"}, {key: "f", desc: "filter", prio: 3}, {key: "r", desc: "refresh", prio: 4},
			{key: "x", desc: "terminate", danger: true, sep: true}, {key: "X", desc: "force kill", danger: true, prio: 2},
			{key: "?", desc: "help", sep: true}, {key: "q", desc: "quit"},
		}
	default:
		hs = []hint{
			{key: "↑↓", desc: "move"}, {key: "←→", desc: "fold", prio: 3}, {key: "[ ]", desc: "fold all", prio: 5}, {key: "t", desc: "view", prio: 2}, {key: "s", desc: "sort", prio: 4},
			{key: "/", desc: "search", sep: true, prio: 2}, {key: "f", desc: "filter", prio: 3},
			{key: "space", desc: "select", sep: true, prio: 3}, {key: "c", desc: "subtree", prio: 5}, {key: "a", desc: "all", prio: 5}, {key: "u", desc: "none", prio: 5},
			{key: "enter", desc: "details", sep: true}, {key: "r", desc: "refresh", prio: 4},
			{key: "x", desc: "terminate", danger: true, sep: true}, {key: "X", desc: "force kill", danger: true, prio: 3}, {key: "p", desc: "purge cache", danger: true, prio: 4},
			{key: "tab", desc: "tiles", sep: true, prio: 2},
			{key: "?", desc: "help", sep: true}, {key: "q", desc: "quit"},
		}
	}
	if canCleanSwap && !m.help && !m.searching && !m.filtering && !m.detail && m.conf == nil && m.tile < 0 && !m.focus && m.mode != modeFlame {
		hs = insertAfter(hs, "p", hint{key: "S", desc: "empty swap", danger: true, prio: 3})
	}
	if m.search != "" && !m.searching && !m.detail && m.conf == nil && !m.help {
		hs = append([]hint{{key: "n N", desc: "next / prev", prio: 2}, {key: "esc", desc: "clear search", prio: 3}}, hs...)
	}
	return fitRow(hs, m.w)
}

// helpView lists every key, grouped, for when the one-line bar had to drop some.
func (m model) helpView() string {
	section := func(title string, hs ...hint) string {
		var b strings.Builder
		b.WriteString(sHead.Render(title) + "\n")
		for _, h := range hs {
			b.WriteString("  " + renderHint(h, styleFull) + "\n")
		}
		return b.String()
	}
	left := section("Move",
		hint{key: "↑ ↓", desc: "move the cursor"}, hint{key: "← →", desc: "collapse / expand (← on a leaf: go to parent)"},
		hint{key: "[ ]", desc: "collapse / expand everything"}, hint{key: "t", desc: "cycle views: tree, by app, flame, flat"},
		hint{key: "s", desc: "cycle sort: swapped, footprint, resident, pid, name"}) + "\n" +
		section("Find",
			hint{key: "/", desc: "search, then n / N for next / previous match"}, hint{key: "f", desc: "filter the list"},
			hint{key: "esc", desc: "clear search and filter"})
	right := section("Select and inspect",
		hint{key: "space", desc: "select the row"}, hint{key: "c", desc: "select its whole subtree / group"},
		hint{key: "a", desc: "select all"}, hint{key: "u", desc: "select none"},
		hint{key: "enter", desc: "details with history chart (or expand a group)"}, hint{key: "r", desc: "refresh now"},
		hint{key: "tab", desc: "focus the dashboard tiles, then ← → and enter"}, hint{key: "1-5 / click", desc: "open a tile directly: big chart and full legend"}) + "\n" +
		section("Free memory",
			hint{key: "x", desc: "terminate (SIGTERM)", danger: true}, hint{key: "X", desc: "force kill (SIGKILL)", danger: true},
			hint{key: "p", desc: "purge / drop caches (root)", danger: true},
			hint{key: "S", desc: "empty swap, where the OS allows it (Linux, root)", danger: true}) + "\n" +
		section("Flame view", hint{key: "↓ ↑ ← →", desc: "child, parent, neighbours"}, hint{key: "enter / esc", desc: "zoom in / out"})
	body := lipgloss.JoinHorizontal(lipgloss.Top, left, "    ", right)
	if m.w < 140 { // not enough room for two columns
		body = left + "\n" + right
	}
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("39")).Padding(0, 1).Render(body)
}

// insertAfter puts h right after the hint whose key is key (or appends it).
func insertAfter(hs []hint, key string, h hint) []hint {
	for i, x := range hs {
		if x.key == key {
			out := append([]hint(nil), hs[:i+1]...)
			out = append(out, h)
			return append(out, hs[i+1:]...)
		}
	}
	return append(hs, h)
}
