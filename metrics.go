package main

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
)

const tileCount = 5

var tileNames = [tileCount]string{"PRESSURE", "CPU", "RAM", "SWAP", "DISK"}

// stackChart draws stacked series as columns of eighth-height blocks, newest on the right.
// series[k][j] is the value of series k at sample j; colors[k] is its colour.
func stackChart(series [][]float64, colors []string, width, height int, max float64) []string {
	rows := make([]string, height)
	if len(series) == 0 || len(series[0]) == 0 || width < 1 || height < 1 {
		for i := range rows {
			rows[i] = strings.Repeat(" ", width)
		}
		return rows
	}
	n := len(series[0])
	first := 0
	if n > width {
		first = n - width
	}
	styles := make([]lipgloss.Style, len(colors))
	for i, c := range colors {
		styles[i] = lipgloss.NewStyle().Foreground(lipgloss.Color(c))
	}
	cols := n - first
	total := height * 8

	// cell[r][x] = (rune, series index); built bottom-up
	for r := 0; r < height; r++ {
		var line strings.Builder
		line.WriteString(strings.Repeat(" ", width-cols))
		runStyle, runBuf := -2, strings.Builder{}
		flush := func() {
			if runBuf.Len() == 0 {
				return
			}
			if runStyle >= 0 {
				line.WriteString(styles[runStyle].Render(runBuf.String()))
			} else {
				line.WriteString(runBuf.String())
			}
			runBuf.Reset()
		}
		for j := first; j < n; j++ {
			// cumulative boundaries in eighths for this sample
			var cum float64
			bounds := make([]int, len(series))
			for k := range series {
				cum += series[k][j]
				b := 0
				if max > 0 {
					b = int(cum/max*float64(total) + 0.5)
				}
				bounds[k] = b
			}
			level := bounds[len(bounds)-1]
			base := r * 8
			ch, pos := ' ', 0
			switch {
			case level >= base+8:
				ch, pos = '█', base+4
			case level > base:
				ch, pos = sparkRunes[level-base-1], level
			}
			si := -1
			if ch != ' ' {
				si = len(series) - 1
				for k, b := range bounds {
					if pos <= b {
						si = k
						break
					}
				}
			}
			if si != runStyle {
				flush()
				runStyle = si
			}
			runBuf.WriteRune(ch)
		}
		flush()
		rows[height-1-r] = line.String()
	}
	return rows
}

// chartBlock renders a titled stacked chart with a y axis (top / middle / bottom labels) and a time axis.
func (m model) chartBlock(title string, series [][]float64, colors []string, max float64, labels [3]string, height int) string {
	width := m.w - 12
	if width < 20 {
		width = 20
	}
	if width > histMax {
		width = histMax
	}
	var b strings.Builder
	span := ""
	if h := m.hist; len(h) > 1 {
		span = sDim.Render(fmt.Sprintf("   last %s, one sample every ~3 s", h[len(h)-1].At.Sub(h[0].At).Round(time.Second)))
	}
	b.WriteString(sHead.Render(title) + span + "\n")
	if len(m.hist) < 2 {
		b.WriteString(sDim.Render("collecting samples…") + "\n")
		return b.String()
	}
	rows := stackChart(series, colors, width, height, max)
	for i, row := range rows {
		label := ""
		switch i {
		case 0:
			label = labels[0]
		case height / 2:
			label = labels[1]
		case height - 1:
			label = labels[2]
		}
		b.WriteString(sDim.Render(fmt.Sprintf("%9s ", label)) + row + "\n")
	}
	left := "-" + span2(m.hist)
	pad := width - len(left) - len("now")
	if pad < 1 {
		pad = 1
	}
	b.WriteString(sDim.Render(strings.Repeat(" ", 10)+left+strings.Repeat(" ", pad)+"now") + "\n")
	return b.String()
}

func span2(h []Sys) string {
	if len(h) < 2 {
		return "0s"
	}
	return span(h[len(h)-1].At.Sub(h[0].At))
}

func (m model) chartHeight(legendLines int) int {
	h := m.h - strings.Count(m.headerView(), "\n") - legendLines - 5
	if h < 4 {
		h = 4
	}
	if h > 14 {
		h = 14
	}
	return h
}

func legendRow(color, name, value, note string) string {
	return fmt.Sprintf("%s %-14s %12s  %s", col(color, "■"), name, value, sDim.Render(note))
}

func pctOf(n, total int64) string {
	if total == 0 {
		return "-"
	}
	return fmt.Sprintf("%.0f%%", float64(n)/float64(total)*100)
}

// sigRow is one input of the pressure verdict with the thresholds that trigger it.
type sigRow struct {
	name, now, warn, bad string
	level                int
}

// signalRows lists every signal behind the pressure verdict, using the same thresholds as assess.
func signalRows(y Sys) []sigRow {
	const MB = 1 << 20
	lv := func(v, warn, bad float64) int {
		switch {
		case v > bad:
			return 2
		case v > warn:
			return 1
		}
		return 0
	}
	kernel := [...]string{"?", "normal", "warning", "?", "critical"}
	kl := 0
	switch y.Level {
	case 2:
		kl = 1
	case 4:
		kl = 2
	}
	kname := "normal"
	if y.Level >= 1 && y.Level <= 4 {
		kname = kernel[y.Level]
	}
	swapFull := 0.0
	if y.Swap.Total > 0 {
		swapFull = float64(y.Swap.Used) / float64(y.Swap.Total) * 100
	}
	comp := 0.0
	if y.MemTotal > 0 {
		comp = float64(y.Compressor) / float64(y.MemTotal) * 100
	}
	avail := lv(float64(100-y.FreePct), 80, 90)
	if y.FreePct == 0 {
		avail = 0
	}
	load := 0.0
	if y.Cores > 0 {
		load = y.Load1 / float64(y.Cores)
	}
	return []sigRow{
		{"kernel memory pressure", kname, "warning", "critical", kl},
		{"swap fullness", fmt.Sprintf("%.0f%%", swapFull), "> 80%", "> 95%", lv(swapFull, 80, 95)},
		{"swap out", fmt.Sprintf("%.1f MB/s", y.SwapOutBps/MB), "> 5 MB/s", "> 50 MB/s", lv(y.SwapOutBps/MB, 5, 50)},
		{"swap in", fmt.Sprintf("%.1f MB/s", y.SwapInBps/MB), "> 5 MB/s", "> 50 MB/s", lv(y.SwapInBps/MB, 5, 50)},
		{"compressor size", fmt.Sprintf("%.0f%% of RAM", comp), "> 35%", "-", lv(comp, 35, 1e9)},
		{"memory available", fmt.Sprintf("%d%%", y.FreePct), "< 20%", "< 10%", avail},
		{"CPU busy", fmt.Sprintf("%.0f%%", y.CPUBusy()), "> 90%", "-", lv(y.CPUBusy(), 90, 1e9)},
		{"load per core", fmt.Sprintf("%.2f", load), "> 1.5", "-", lv(load, 1.5, 1e9)},
	}
}

func statusChip(level int) string {
	return lipgloss.NewStyle().Foreground(sevColor(level)).Bold(true).Render([...]string{"● ok", "● WARN", "● CRIT"}[level])
}

// tileScreen is the full-size view of one tile: a big chart and the full legend.
func (m model) tileScreen() string {
	y, s, hist := m.sys, m.snap, m.hist
	if !y.OK {
		return sDim.Render("measuring…") + "\n"
	}
	var b strings.Builder
	const MB = 1 << 20
	sev := func(l int) string { return string(sevColor(l)) }

	switch m.tile {
	case 0: // PRESSURE
		pr := assess(y)
		rows := signalRows(y)
		h := m.chartHeight(len(rows) + 8)
		low, med, high := make([]float64, len(hist)), make([]float64, len(hist)), make([]float64, len(hist))
		for i, x := range hist {
			switch assess(x).Level {
			case 0:
				low[i] = 1
			case 1:
				med[i] = 2
			default:
				high[i] = 3
			}
		}
		b.WriteString(sTitle.Render("PRESSURE") + "  " + badge[pr.Level].Render(pr.Label) + sDim.Render("   "+strings.Join(pr.Reasons, "; ")) + "\n\n")
		b.WriteString(m.chartBlock("verdict over time", [][]float64{low, med, high}, []string{sev(0), sev(1), sev(2)}, 3, [3]string{"HIGH", "MEDIUM", "LOW"}, h))
		b.WriteString("\n" + sHead.Render("signals behind the verdict") + "\n")
		b.WriteString(sDim.Render(fmt.Sprintf("  %-24s %-14s %-11s %-11s %s", "signal", "now", "warn", "critical", "status")) + "\n")
		for _, r := range rows {
			b.WriteString(fmt.Sprintf("  %-24s %-14s %-11s %-11s %s\n", r.name, r.now, sDim.Render(fmt.Sprintf("%-11s", r.warn)), sDim.Render(fmt.Sprintf("%-11s", r.bad)), statusChip(r.level)))
		}
		b.WriteString("\n" + sDim.Render("Used swap alone is not pressure. What hurts is swap traffic (in/out), a full swap, and the kernel's own level.") + "\n")

	case 1: // CPU
		h := m.chartHeight(8)
		user, sys := series(hist, func(x Sys) float64 { return x.CPUUser }), series(hist, func(x Sys) float64 { return x.CPUSys })
		b.WriteString(sTitle.Render("CPU") + sDim.Render(fmt.Sprintf("   %.0f%% busy", y.CPUBusy())) + "\n\n")
		b.WriteString(m.chartBlock("CPU usage over time", [][]float64{user, sys}, []string{"114", "214"}, 100, [3]string{"100%", "50%", "0"}, h))
		b.WriteString("\n" + legendRow("114", "user", fmt.Sprintf("%.1f%%", y.CPUUser), "your apps") + "\n")
		b.WriteString(legendRow("214", "system", fmt.Sprintf("%.1f%%", y.CPUSys), "the kernel: drivers, paging, I/O") + "\n")
		b.WriteString(legendRow("238", "idle", fmt.Sprintf("%.1f%%", y.CPUIdle), "") + "\n")
		load := 0.0
		if y.Cores > 0 {
			load = y.Load1 / float64(y.Cores)
		}
		b.WriteString(fmt.Sprintf("\n%s %.2f on %d cores (%.2f per core; above ~1.5 per core means processes are queueing)\n", sHead.Render("load average"), y.Load1, y.Cores, load))

	case 2: // RAM
		h := m.chartHeight(11)
		pick := func(f func(Sys) int64) []float64 {
			return series(hist, func(x Sys) float64 { return float64(f(x)) })
		}
		app, wired := pick(func(x Sys) int64 { return x.App }), pick(func(x Sys) int64 { return x.Wired })
		comp, cache, free := pick(func(x Sys) int64 { return x.Compressor }), pick(func(x Sys) int64 { return x.Cached }), pick(func(x Sys) int64 { return x.Unused })
		b.WriteString(sTitle.Render("RAM") + sDim.Render(fmt.Sprintf("   %s used of %s", human(y.MemUsed), human(y.MemTotal))) + "\n\n")
		b.WriteString(m.chartBlock("where memory goes, over time", [][]float64{app, wired, comp, cache, free},
			[]string{"75", "203", "177", "108", "238"}, float64(y.MemTotal), [3]string{human(y.MemTotal), human(y.MemTotal / 2), "0"}, h))
		T := y.MemTotal
		b.WriteString("\n" + legendRow("75", "app memory", human(y.App), pctOf(y.App, T)+"  anonymous memory your apps are using") + "\n")
		b.WriteString(legendRow("203", "wired", human(y.Wired), pctOf(y.Wired, T)+"  pinned by the kernel, can never be swapped") + "\n")
		b.WriteString(legendRow("177", "compressed", human(y.Compressor), pctOf(y.Compressor, T)+"  RAM holding compressed pages (cheaper than swap)") + "\n")
		b.WriteString(legendRow("108", "cache", human(y.Cached), pctOf(y.Cached, T)+"  file cache, reclaimable instantly: counts as available") + "\n")
		b.WriteString(legendRow("238", "free", human(y.Unused), pctOf(y.Unused, T)+"  untouched; the OS keeps this small on purpose") + "\n")
		b.WriteString(fmt.Sprintf("\n%s = app + wired + compressed = %s     %s %d%%\n", sHead.Render("used"), human(y.MemUsed), sHead.Render("available"), y.FreePct))

	case 3: // SWAP
		h := m.chartHeight(15)
		used := series(hist, func(x Sys) float64 { return float64(x.Swap.Used) })
		in, out := series(hist, func(x Sys) float64 { return x.SwapInBps }), series(hist, func(x Sys) float64 { return x.SwapOutBps })
		pk := peak(append(append([]float64{}, in...), out...), MB)
		frac := 0.0
		if s.Swap.Total > 0 {
			frac = float64(s.Swap.Used) / float64(s.Swap.Total)
		}
		b.WriteString(sTitle.Render("SWAP") + sDim.Render(fmt.Sprintf("   %s of %s used (%.0f%%)", human(s.Swap.Used), human(s.Swap.Total), frac*100)) + "\n\n")
		b.WriteString(m.chartBlock("swap used over time", [][]float64{used}, []string{sev(frac2level(frac, 0.8, 0.95))}, float64(maxI64(s.Swap.Total, 1)), [3]string{human(s.Swap.Total), human(s.Swap.Total / 2), "0"}, h))
		b.WriteString("\n" + m.chartBlock("swap traffic (stacked)", [][]float64{out, in}, []string{"203", "214"}, niceMax(pk), [3]string{rate(niceMax(pk)), "", "0"}, 4))
		b.WriteString("\n" + legendRow("203", "swap out", rate(y.SwapOutBps), "RAM pushed to disk; sustained values mean memory is short") + "\n")
		b.WriteString(legendRow("214", "swap in", rate(y.SwapInBps), "pages read back; apps stall while waiting for these") + "\n")
		dir := "-"
		if len(s.Files) > 0 {
			dir = s.Files[0].Path[:strings.LastIndex(s.Files[0].Path, "/")+1] + "swapfile*"
		}
		enc := ""
		if s.Swap.Encrypted {
			enc = ", encrypted"
		}
		b.WriteString(fmt.Sprintf("\n%s %d files in %s, %s%s\n", sHead.Render("on disk"), len(s.Files), dir, human(filesSize(s)), enc))
		b.WriteString(sHead.Render("biggest holders") + sDim.Render("  (swapped or compressed, from the process list)") + "\n")
		procs := append([]Proc(nil), s.Procs...)
		sort.Slice(procs, func(i, j int) bool { return procs[i].Swapped > procs[j].Swapped })
		for i, p := range procs {
			if i >= 5 {
				break
			}
			b.WriteString(fmt.Sprintf("  %10s  %s [%d]\n", human(p.Swapped), p.Name, p.PID))
		}

	case 4: // DISK
		h := m.chartHeight(9)
		rd, wr := series(hist, func(x Sys) float64 { return x.ReadIOPS }), series(hist, func(x Sys) float64 { return x.WriteIOPS })
		tot := series(hist, func(x Sys) float64 { return x.ReadIOPS + x.WriteIOPS })
		var sumR, sumW float64
		for i := range rd {
			sumR += rd[i]
			sumW += wr[i]
		}
		n := float64(maxInt(len(rd), 1))
		mx := niceMax(peak(tot, 100))
		b.WriteString(sTitle.Render("DISK") + sDim.Render(fmt.Sprintf("   %s IOPS now", kfmt(y.ReadIOPS+y.WriteIOPS))) + "\n\n")
		b.WriteString(m.chartBlock("disk operations per second", [][]float64{rd, wr}, []string{"75", "214"}, mx, [3]string{kfmt(mx), kfmt(mx / 2), "0"}, h))
		b.WriteString("\n" + legendRow("75", "reads", kfmt(y.ReadIOPS)+"/s", fmt.Sprintf("average %s, peak %s", kfmt(sumR/n), kfmt(peak(rd, 0)))) + "\n")
		b.WriteString(legendRow("214", "writes", kfmt(y.WriteIOPS)+"/s", fmt.Sprintf("average %s, peak %s", kfmt(sumW/n), kfmt(peak(wr, 0)))) + "\n")
		b.WriteString(fmt.Sprintf("\n%s heavy swap-out shows up here as a burst of writes; compare with the SWAP tile.\n", sHead.Render("tip")))
	}
	return b.String()
}

func maxI64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
