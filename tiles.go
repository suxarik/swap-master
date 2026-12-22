package main

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

const tileMin = 26 // narrowest comfortable tile, border included

func gib(n int64) string { return fmt.Sprintf("%.1fG", float64(n)/(1<<30)) }

func col(c string, s string) string {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(c)).Render(s)
}

// severity colours shared by the tile borders
func sevColor(level int) lipgloss.Color {
	return [...]lipgloss.Color{"42", "214", "196"}[level]
}

func frac2level(f, warn, bad float64) int {
	switch {
	case f >= bad:
		return 2
	case f >= warn:
		return 1
	}
	return 0
}

// tile draws one bordered card: title on the left, a big value on the right,
// then up to four content lines. Every tile has the same height so they line up.
func tile(state int, outer int, title, value string, valueColor lipgloss.Color, border lipgloss.Color, lines ...string) string {
	inner := outer - 4 // border (2) + padding (2)
	if inner < 8 {
		inner = 8
	}
	gap := inner - lipgloss.Width(title) - lipgloss.Width(value)
	if gap < 1 {
		gap = 1
	}
	head := sDim.Render(title) + strings.Repeat(" ", gap) + lipgloss.NewStyle().Bold(true).Foreground(valueColor).Render(value)
	body := []string{head}
	for i := 0; i < 4; i++ {
		l := ""
		if i < len(lines) {
			l = lines[i]
		}
		body = append(body, l)
	}
	bd := lipgloss.RoundedBorder()
	switch state {
	case 2: // its full screen is open: heavy white border
		bd = lipgloss.ThickBorder()
		border = lipgloss.Color("15")
	case 1: // keyboard focus: double cyan border
		bd = lipgloss.DoubleBorder()
		border = lipgloss.Color("51")
	}
	return lipgloss.NewStyle().Border(bd).BorderForeground(border).Padding(0, 1).
		Width(outer - 2).Render(strings.Join(body, "\n"))
}

func series(h []Sys, f func(Sys) float64) []float64 {
	out := make([]float64, len(h))
	for i, s := range h {
		out[i] = f(s)
	}
	return out
}

func spark(vals []float64, w int, scale float64, c string) string {
	if len(vals) < 2 {
		return sDim.Render(strings.Repeat("·", w))
	}
	return col(c, sparkline(vals, w, scale))
}

// stackedBar draws app / wired / compressed / cache / free as coloured segments.
func stackedBar(y Sys, w int) string {
	type sg struct {
		b int64
		c string
	}
	parts := []sg{{y.App, "75"}, {y.Wired, "203"}, {y.Compressor, "177"}, {y.Cached, "108"}, {y.Unused, "238"}}
	var b strings.Builder
	used := 0
	for i, p := range parts {
		n := 0
		if y.MemTotal > 0 {
			n = int(float64(p.b)/float64(y.MemTotal)*float64(w) + 0.5)
		}
		if i == len(parts)-1 || used+n > w {
			n = w - used
		}
		if n < 0 {
			n = 0
		}
		used += n
		b.WriteString(col(p.c, strings.Repeat("█", n)))
	}
	return b.String()
}

const tileH = 7 // rows one tile takes: border, title line, four content lines, border

// tileGeom returns how many tiles fit per row and how wide each one is.
func tileGeom(w int) (perRow, outer int) {
	per := w / tileMin
	if per < 1 {
		per = 1
	}
	if per > tileCount {
		per = tileCount
	}
	rowsN := (tileCount + per - 1) / per
	perRow = (tileCount + rowsN - 1) / rowsN // balance the rows: 5 -> 3+2 rather than 4+1
	return perRow, w / perRow
}

// tileAt maps a screen position to a tile index, or -1. The title line is row 0, tiles start at row 1.
func tileAt(x, y, w int) int {
	if y < 1 || x < 0 || x >= w {
		return -1
	}
	perRow, outer := tileGeom(w)
	idx := (y-1)/tileH*perRow + x/outer
	if x/outer >= perRow || idx >= tileCount {
		return -1
	}
	return idx
}

// tilesView is the dashboard: one row of tiles (wrapping onto more rows only on narrow terminals).
func (m model) tilesView() string {
	y, s := m.sys, m.snap
	perRow, outer := tileGeom(m.w)
	iw := outer - 4

	if !y.OK {
		var ts []string
		for _, n := range []string{"PRESSURE", "CPU", "RAM", "SWAP", "DISK"} {
			ts = append(ts, tile(0, outer, n, "…", "244", "240", sDim.Render("measuring…")))
		}
		return joinTiles(ts, perRow)
	}

	pr := assess(y)
	hist := m.hist

	// pressure
	pLevels := series(hist, func(x Sys) float64 { return float64(assess(x).Level) })
	reason := func(i int) string {
		if i < len(pr.Reasons) {
			return trunc(pr.Reasons[i], iw)
		}
		return ""
	}
	meter := ""
	for i := 0; i < 3; i++ {
		c := "238"
		if i <= pr.Level {
			c = string(sevColor(pr.Level))
		}
		meter += col(c, "▰▰▰▰▰▰")
		if i < 2 {
			meter += " "
		}
	}
	pt := tile(m.tileState(0), outer, "PRESSURE", pr.Label, sevColor(pr.Level), sevColor(pr.Level),
		meter, spark(pLevels, iw, 2, string(sevColor(pr.Level))), sDim.Render(reason(0)), sDim.Render(reason(1)))

	// cpu
	cpuL := frac2level(y.CPUBusy()/100, 0.7, 0.9)
	ct := tile(m.tileState(1), outer, "CPU", fmt.Sprintf("%.0f%%", y.CPUBusy()), sevColor(cpuL), sevColor(cpuL),
		bar(y.CPUBusy()/100, iw), spark(series(hist, func(x Sys) float64 { return x.CPUBusy() }), iw, 100, "114"),
		fmt.Sprintf("load %.1f / %d cores", y.Load1, y.Cores),
		sDim.Render(fmt.Sprintf("user %.0f%%  sys %.0f%%", y.CPUUser, y.CPUSys)))

	// ram
	availFrac := float64(y.FreePct) / 100
	ramL := 0
	switch {
	case y.Level == 4 || (y.FreePct > 0 && y.FreePct < 10):
		ramL = 2
	case y.Level == 2 || (y.FreePct > 0 && y.FreePct < 20):
		ramL = 1
	}
	_ = availFrac
	usedPct := func(x Sys) float64 {
		if x.MemTotal == 0 {
			return 0
		}
		return float64(x.MemUsed) / float64(x.MemTotal) * 100
	}
	rt := tile(m.tileState(2), outer, "RAM", fmt.Sprintf("%s/%s", gib(y.MemUsed), gib(y.MemTotal)), sevColor(ramL), sevColor(ramL),
		stackedBar(y, iw), spark(series(hist, usedPct), iw, 100, "75"),
		col("75", "app "+gib(y.App))+" "+col("203", labelWired+" "+gib(y.Wired)),
		col("177", labelCompShort+" "+gib(y.Compressor))+" "+col("108", "cache "+gib(y.Cached))+sDim.Render(fmt.Sprintf(" %d%%", y.FreePct)))

	// swap
	swFrac := 0.0
	if s.Swap.Total > 0 {
		swFrac = float64(s.Swap.Used) / float64(s.Swap.Total)
	}
	swL := frac2level(swFrac, 0.8, 0.95)
	st := tile(m.tileState(3), outer, "SWAP", fmt.Sprintf("%.0f%%", swFrac*100), sevColor(swL), sevColor(swL),
		bar(swFrac, iw), spark(series(hist, func(x Sys) float64 { return x.SwapOutBps }), iw, peak(series(hist, func(x Sys) float64 { return x.SwapOutBps }), 1<<20), "203"),
		fmt.Sprintf("%s of %s used", gib(s.Swap.Used), gib(s.Swap.Total)),
		sDim.Render(trunc(fmt.Sprintf("in %s  out %s", rate(y.SwapInBps), rate(y.SwapOutBps)), iw)))

	// disk
	io := y.ReadIOPS + y.WriteIOPS
	ioSeries := series(hist, func(x Sys) float64 { return x.ReadIOPS + x.WriteIOPS })
	rShare := 0.0
	if io > 0 {
		rShare = y.ReadIOPS / io
	}
	n := int(rShare*float64(iw) + 0.5)
	rwBar := col("75", strings.Repeat("█", n)) + col("214", strings.Repeat("█", iw-n))
	dt := tile(m.tileState(4), outer, "DISK", kfmt(io)+" IOPS", "75", "240",
		rwBar, spark(ioSeries, iw, peak(ioSeries, 100), "75"),
		col("75", "read "+kfmt(y.ReadIOPS))+" "+col("214", "write "+kfmt(y.WriteIOPS)),
		sDim.Render(trunc(fmt.Sprintf("%d swap files, %s", len(s.Files), gib(filesSize(s))), iw)))

	return joinTiles([]string{pt, ct, rt, st, dt}, perRow)
}

func filesSize(s Snapshot) int64 {
	var n int64
	for _, f := range s.Files {
		n += f.Size
	}
	return n
}

func joinTiles(ts []string, perRow int) string {
	var rows []string
	for i := 0; i < len(ts); i += perRow {
		end := i + perRow
		if end > len(ts) {
			end = len(ts)
		}
		rows = append(rows, lipgloss.JoinHorizontal(lipgloss.Top, ts[i:end]...))
	}
	return strings.Join(rows, "\n")
}

// tileState is 2 for the tile whose screen is open, 1 for the keyboard-focused tile, else 0.
func (m model) tileState(i int) int {
	switch {
	case m.tile == i:
		return 2
	case m.focus && m.tile < 0 && m.focusTile == i:
		return 1
	}
	return 0
}
