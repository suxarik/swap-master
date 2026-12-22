package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
)

const histMax = 120 // samples kept: about six minutes at one sample every ~3 s

var sparkRunes = []rune("▁▂▃▄▅▆▇█")

// sparkline draws the newest `width` values right-aligned (newest on the right).
// Values are scaled to max, so a flat series stays flat instead of looking busy.
func sparkline(vals []float64, width int, max float64) string {
	if width <= 0 {
		return ""
	}
	if len(vals) > width {
		vals = vals[len(vals)-width:]
	}
	var b strings.Builder
	b.WriteString(strings.Repeat(" ", width-len(vals)))
	for _, v := range vals {
		i := 0
		if max > 0 && v > 0 {
			i = int(v / max * float64(len(sparkRunes)-1))
		}
		if i < 0 {
			i = 0
		}
		if i >= len(sparkRunes) {
			i = len(sparkRunes) - 1
		}
		b.WriteRune(sparkRunes[i])
	}
	return b.String()
}

func peak(vals []float64, floor float64) float64 {
	m := floor
	for _, v := range vals {
		if v > m {
			m = v
		}
	}
	return m
}

type series struct {
	name  string
	vals  []float64
	floor float64 // smallest scale, so tiny noise is not stretched to full height
	fixed float64 // if >0, always scale to this
	color lipgloss.Color
	fmtv  func(float64) string
}

func (m model) historyView() string {
	h := m.hist
	if len(h) < 2 {
		return sDim.Render("history  collecting samples…")
	}
	const MB = 1 << 20
	col := func(f func(Sys) float64) []float64 {
		out := make([]float64, len(h))
		for i, s := range h {
			out[i] = f(s)
		}
		return out
	}
	mbps := func(v float64) string { return fmt.Sprintf("%.1f MB/s", v/MB) }
	pressure := make([]float64, len(h))
	for i, s := range h {
		pressure[i] = float64(assess(s).Level)
	}
	items := []series{
		{"pressure", pressure, 2, 2, lipgloss.Color("213"), func(v float64) string { return [...]string{"low", "medium", "high"}[int(v)] }},
		{"swap out", col(func(s Sys) float64 { return s.SwapOutBps }), MB, 0, lipgloss.Color("203"), mbps},
		{"swap in", col(func(s Sys) float64 { return s.SwapInBps }), MB, 0, lipgloss.Color("214"), mbps},
		{"CPU", col(func(s Sys) float64 { return s.CPUBusy() }), 100, 100, lipgloss.Color("114"), func(v float64) string { return fmt.Sprintf("%.0f%%", v) }},
		{"disk", col(func(s Sys) float64 { return s.ReadIOPS + s.WriteIOPS }), 100, 0, lipgloss.Color("75"), func(v float64) string { return kfmt(v) + " IOPS" }},
	}

	// pick a sparkline width so that two or three items fit per line
	sw := 20
	if m.w < 110 {
		sw = 12
	}
	var parts []string
	for _, it := range items {
		scale := it.fixed
		if scale == 0 {
			scale = peak(it.vals, it.floor)
		}
		cur := it.vals[len(it.vals)-1]
		spark := lipgloss.NewStyle().Foreground(it.color).Render(sparkline(it.vals, sw, scale))
		parts = append(parts, fmt.Sprintf("%s %s %s", sDim.Render(fmt.Sprintf("%-8s", it.name)), spark, it.fmtv(cur)))
	}

	span := ""
	if first, last := h[0].At, h[len(h)-1].At; !first.IsZero() && last.After(first) {
		span = fmt.Sprintf(" (last %s)", last.Sub(first).Round(time.Second))
	}
	// wrap the items to the terminal width
	lines := []string{sTitle.Render("history") + sDim.Render(span)}
	cur, curW := "", 0
	for _, p := range parts {
		w := lipgloss.Width(p)
		if cur != "" && curW+3+w > m.w {
			lines = append(lines, cur)
			cur, curW = "", 0
		}
		if cur != "" {
			cur += "   "
			curW += 3
		}
		cur += p
		curW += w
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	return strings.Join(lines, "\n")
}
