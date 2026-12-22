package main

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

const (
	pidHistMax   = 400             // samples kept per process
	detailSample = 2 * time.Second // how often the open process is re-measured
	chartMinH    = 3
	chartMaxH    = 10
	detailChrome = 26 // lines of the detail view that are not the chart
)

// PSample is one measurement of one process.
type PSample struct {
	At                      time.Time
	Swapped, Footprint, RSS int64
}

type pidSampleMsg struct {
	pid  int
	name string
	s    PSample
	ok   bool
	gen  int
}
type detailTick struct{ pid, gen int }

// samplePID measures a single process; footprint -p is cheap (about 0.1 s).
func samplePID(pid int, name string, gen int) tea.Cmd {
	return func() tea.Msg {
		fps, err := runFootprint("-p", strconv.Itoa(pid))
		if err != nil || len(fps) == 0 {
			return pidSampleMsg{pid: pid, name: name, gen: gen}
		}
		fp := fps[0]
		var swapped int64
		for _, c := range fp.Categories {
			swapped += c.Swapped
		}
		var rss int64
		if out, err := exec.Command("ps", "-o", "rss=", "-p", strconv.Itoa(pid)).Output(); err == nil {
			n, _ := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
			rss = n * 1024
		}
		return pidSampleMsg{pid: pid, name: name, gen: gen, ok: true,
			s: PSample{At: time.Now(), Swapped: swapped, Footprint: fp.Footprint, RSS: rss}}
	}
}

func tickDetail(pid, gen int) tea.Cmd {
	return tea.Tick(detailSample, func(time.Time) tea.Msg { return detailTick{pid, gen} })
}

// recordPID appends a sample to the process's own history. A reused PID
// (different name) starts a fresh history so two processes never share a graph.
func (m *model) recordPID(pid int, name string, s PSample) {
	if m.pidName[pid] != name {
		m.pidName[pid] = name
		m.pidHist[pid] = nil
	}
	h := append(m.pidHist[pid], s)
	if len(h) > pidHistMax {
		h = h[len(h)-pidHistMax:]
	}
	m.pidHist[pid] = h
}

// bigChart draws a bar chart `height` rows tall using eighth-height blocks,
// newest sample on the right. Returns the rows from top to bottom.
func bigChart(vals []float64, width, height int, max float64) []string {
	if len(vals) > width {
		vals = vals[len(vals)-width:]
	}
	rows := make([]string, height)
	for r := height - 1; r >= 0; r-- {
		var b strings.Builder
		b.WriteString(strings.Repeat(" ", width-len(vals)))
		for _, v := range vals {
			level := 0
			if max > 0 {
				level = int(v/max*float64(height*8) + 0.5)
			}
			base := r * 8
			switch {
			case level >= base+8:
				b.WriteRune('█')
			case level > base:
				b.WriteRune(sparkRunes[level-base-1])
			default:
				b.WriteRune(' ')
			}
		}
		rows[height-1-r] = b.String()
	}
	return rows
}

// niceMax rounds up so the axis ends on a friendly number.
func niceMax(v float64) float64 {
	if v <= 0 {
		return 1 << 20
	}
	v *= 1.1
	unit := float64(1 << 20)
	for _, u := range []float64{1 << 30, 1 << 20, 1 << 10} {
		if v >= u {
			unit = u
			break
		}
	}
	n := v / unit
	step := 1.0
	switch {
	case n > 500:
		step = 100
	case n > 100:
		step = 50
	case n > 20:
		step = 10
	case n > 5:
		step = 5
	}
	return float64(int(n/step)+1) * step * unit
}

func span(d time.Duration) string {
	d = d.Round(time.Second)
	if d >= time.Minute {
		return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
	}
	return d.String()
}

// processChart is the large per-process history shown in the details view.
func (m model) processChart(p Proc) string {
	h := m.pidHist[p.PID]
	if len(h) < 2 {
		return sDim.Render(fmt.Sprintf("swapped over time: collecting samples (one every %s while this view is open)…", detailSample)) + "\n"
	}
	width := m.w - 12
	if width > pidHistMax {
		width = pidHistMax
	}
	if width < 20 {
		width = 20
	}
	height := m.h - strings.Count(m.headerView(), "\n") - detailChrome - lipgloss.Height(m.hintBar())
	if height < chartMinH {
		height = chartMinH
	}
	if height > chartMaxH {
		height = chartMaxH
	}

	sw := make([]float64, len(h))
	var lo, hi float64 = 1 << 62, 0
	for i, s := range h {
		sw[i] = float64(s.Swapped)
		if sw[i] < lo {
			lo = sw[i]
		}
		if sw[i] > hi {
			hi = sw[i]
		}
	}
	max := niceMax(hi)
	shown := h
	if len(shown) > width {
		shown = shown[len(shown)-width:]
	}

	var b strings.Builder
	b.WriteString(sHead.Render("swapped memory of this process over time") + sDim.Render(fmt.Sprintf("   (%d samples, %s)", len(h), span(h[len(h)-1].At.Sub(h[0].At)))) + "\n")
	chart := bigChart(sw, width, height, max)
	st := lipgloss.NewStyle().Foreground(lipgloss.Color("203"))
	for i, row := range chart {
		label := ""
		switch i {
		case 0:
			label = human(int64(max))
		case height / 2:
			label = human(int64(max / 2))
		case height - 1:
			label = "0"
		}
		b.WriteString(sDim.Render(fmt.Sprintf("%9s ", label)) + st.Render(row) + "\n")
	}
	left := "-" + span(shown[len(shown)-1].At.Sub(shown[0].At))
	pad := width - len(left) - len("now")
	if pad < 1 {
		pad = 1
	}
	b.WriteString(sDim.Render(strings.Repeat(" ", 10)+left+strings.Repeat(" ", pad)+"now") + "\n")

	// trend over the window
	first, last := shown[0], shown[len(shown)-1]
	delta := last.Swapped - first.Swapped
	trend := sDim.Render("steady")
	if dur := last.At.Sub(first.At).Minutes(); dur > 0 && delta != 0 {
		perMin := int64(float64(delta) / dur)
		sign, color := "+", sBad
		if delta < 0 {
			sign, color = "-", sOK
			perMin = -perMin
		}
		trend = color.Render(fmt.Sprintf("%s%s over %s (%s%s/min)", sign, human(abs64(delta)), span(last.At.Sub(first.At)), sign, human(perMin)))
	}
	b.WriteString(fmt.Sprintf("now %s   min %s   max %s   %s\n", human(last.Swapped), human(int64(lo)), human(int64(hi)), trend))

	// the two companion series, small
	fp, rs := make([]float64, len(h)), make([]float64, len(h))
	var fmax, rmax float64
	for i, s := range h {
		fp[i], rs[i] = float64(s.Footprint), float64(s.RSS)
		fmax, rmax = peak([]float64{fp[i]}, fmax), peak([]float64{rs[i]}, rmax)
	}
	sdim := lipgloss.NewStyle().Foreground(lipgloss.Color("75"))
	b.WriteString(fmt.Sprintf("%s %s %s\n", sDim.Render(fmt.Sprintf("%-10s", "footprint")), sdim.Render(sparkline(fp, 40, fmax*2)), human(last.Footprint)))
	b.WriteString(fmt.Sprintf("%s %s %s\n", sDim.Render(fmt.Sprintf("%-10s", "resident")), sdim.Render(sparkline(rs, 40, rmax*2)), human(last.RSS)))
	return b.String()
}

func abs64(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}
