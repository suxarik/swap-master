package main

import (
	"fmt"
	"strings"
	"syscall"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

var (
	sTitle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("212"))
	sDim    = lipgloss.NewStyle().Foreground(lipgloss.Color("244"))
	sHead   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("39"))
	sCursor = lipgloss.NewStyle().Background(lipgloss.Color("236")).Bold(true)
	sWarn   = lipgloss.NewStyle().Foreground(lipgloss.Color("214"))
	sBad    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("196"))
	sOK     = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
	sMatch  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("226"))
)

type sortKey int

const (
	sortSwap sortKey = iota
	sortFootprint
	sortRSS
	sortPID
	sortName
)

func (s sortKey) String() string {
	return [...]string{"swapped", "footprint", "resident", "pid", "name"}[s]
}

type scanMsg struct {
	snap Snapshot
	err  error
}
type sysMsg struct{ sys Sys }
type sysTick struct{}

func sampleCmd() tea.Cmd {
	return func() tea.Msg { return sysMsg{sampleSys()} }
}

type doneMsg struct {
	text string
	err  error
}

type confirm struct {
	action string // "term", "kill", "purge"
	procs  []Proc
	worst  int       // highest risk among procs
	flags  []flagged // processes that are risky to kill, most dangerous first
	typed  string    // what the user has typed (critical kills need "yes")
}

type model struct {
	snap       Snapshot
	sys        Sys
	pidHist    map[int][]PSample // per-process swap history, keyed by PID
	pidName    map[int]string    // guards against PID reuse
	detailPID  int               // the process the details view is bound to
	detailGen  int               // invalidates sample ticks of a closed details view
	detailGone bool              // the inspected process has exited
	hist       []Sys             // recent samples for the history sparklines
	cursor     int
	offset     int
	sel        map[int]bool
	sortBy     sortKey
	mode       viewMode
	flZoom     []int           // path of the block the flame view is zoomed into
	flSel      []int           // path of the selected block, relative to the zoom
	closed     map[string]bool // collapsed tree nodes
	open       map[string]bool // expanded app groups
	filter     string
	filtering  bool
	searching  bool
	search     string
	searchFrom int
	detail     bool
	cmdline    string
	loading    bool
	status     string
	statusBad  bool
	conf       *confirm
	w, h       int
}

func newModel() model {
	return model{pidHist: map[int][]PSample{}, pidName: map[int]string{}, sel: map[int]bool{}, closed: map[string]bool{}, open: map[string]bool{}, mode: modeTree, loading: true, w: 100, h: 30}
}

func rescan() tea.Cmd {
	return func() tea.Msg {
		s, err := scan()
		return scanMsg{s, err}
	}
}

func (m model) Init() tea.Cmd { return tea.Batch(rescan(), sampleCmd()) }

// rows returns the display rows for the current mode, filter and sort.
func (m model) rows() []Row {
	return buildRows(m.snap, m.mode, m.filter, m.sortBy, m.closed, m.open)
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
	case scanMsg:
		m.loading = false
		if msg.err != nil {
			m.status, m.statusBad = msg.err.Error(), true
		} else {
			m.snap = msg.snap
			for _, p := range m.snap.Procs {
				m.recordPID(p.PID, p.Name, PSample{At: m.snap.At, Swapped: p.Swapped, Footprint: p.Footprint, RSS: p.RSS})
			}
			// drop selections of processes that are gone
			alive := map[int]bool{}
			for _, p := range m.snap.Procs {
				alive[p.PID] = true
			}
			for pid := range m.sel {
				if !alive[pid] {
					delete(m.sel, pid)
				}
			}
		}
		m.clamp()
	case doneMsg:
		m.status, m.statusBad = msg.text, msg.err != nil
		if msg.err != nil {
			m.status = msg.err.Error()
		}
		m.loading = true
		return m, tea.Tick(1500*time.Millisecond, func(time.Time) tea.Msg { return rescanTick{} })
	case rescanTick:
		return m, rescan()
	case pidSampleMsg:
		if msg.gen != m.detailGen {
			return m, nil
		}
		if !msg.ok {
			m.detailGone = true
			return m, nil
		}
		m.recordPID(msg.pid, msg.name, msg.s)
		return m, tickDetail(msg.pid, msg.gen)
	case detailTick:
		if m.detail && msg.gen == m.detailGen && !m.detailGone {
			return m, samplePID(msg.pid, m.pidName[msg.pid], msg.gen)
		}
		return m, nil
	case sysMsg:
		m.sys = msg.sys
		if msg.sys.OK {
			m.hist = append(m.hist, msg.sys)
			if len(m.hist) > histMax {
				m.hist = m.hist[len(m.hist)-histMax:]
			}
		}
		return m, tea.Tick(2*time.Second, func(time.Time) tea.Msg { return sysTick{} })
	case sysTick:
		return m, sampleCmd()
	case tea.KeyMsg:
		return m.key(msg)
	}
	return m, nil
}

type rescanTick struct{}

func (m *model) clamp() {
	n := len(m.rows())
	if m.cursor >= n {
		m.cursor = n - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	vis := m.visible()
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+vis {
		m.offset = m.cursor - vis + 1
	}
	if m.offset < 0 {
		m.offset = 0
	}
}

func (m model) visible() int {
	v := m.h - 5 - strings.Count(m.headerView(), "\n") - lipgloss.Height(m.hintBar())
	if v < 3 {
		v = 3
	}
	return v
}

func (m model) targets() []Proc {
	if m.detail {
		if p, ok := m.boundProc(); ok {
			return []Proc{p}
		}
		return nil
	}
	if m.mode == modeFlame {
		return (&m).flameTargets()
	}
	if len(m.sel) > 0 {
		var out []Proc
		for _, p := range m.snap.Procs {
			if m.sel[p.PID] {
				out = append(out, p)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	rows := m.rows()
	if m.cursor < len(rows) {
		return rows[m.cursor].Members
	}
	return nil
}

func (m *model) toggleSel(ps []Proc) {
	all := true
	for _, p := range ps {
		if !m.sel[p.PID] {
			all = false
		}
	}
	for _, p := range ps {
		if all {
			delete(m.sel, p.PID)
		} else {
			m.sel[p.PID] = true
		}
	}
}

// expand sets a row open/closed; returns false if it has nothing to expand.
func (m *model) setOpen(r Row, open bool) bool {
	if !r.HasKids {
		return false
	}
	if m.mode == modeApp {
		m.open[r.Key] = open
	} else {
		m.closed[r.Key] = !open
	}
	return true
}

func (m model) key(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	s := k.String()

	if m.conf != nil {
		c := m.conf
		if c.worst == riskCritical { // dangerous: must type "yes"
			switch s {
			case "enter":
				m.conf = nil
				if strings.EqualFold(strings.TrimSpace(c.typed), "yes") {
					return m, runConfirmed(c)
				}
				m.status, m.statusBad = "cancelled: type yes to confirm a critical kill", false
			case "esc", "ctrl+c":
				m.conf = nil
				m.status, m.statusBad = "cancelled", false
			case "backspace":
				if r := []rune(c.typed); len(r) > 0 {
					c.typed = string(r[:len(r)-1])
				}
			default:
				if len(k.Runes) > 0 {
					c.typed += string(k.Runes)
				}
			}
			return m, nil
		}
		switch s {
		case "y", "Y":
			m.conf = nil
			return m, runConfirmed(c)
		default:
			m.conf = nil
			m.status, m.statusBad = "cancelled", false
		}
		return m, nil
	}

	if m.searching {
		switch s {
		case "enter":
			m.searching = false
		case "esc":
			m.searching, m.search, m.cursor = false, "", m.searchFrom
		case "backspace":
			if r := []rune(m.search); len(r) > 0 {
				m.search = string(r[:len(r)-1])
			}
			m.jump(m.searchFrom, 1, true)
		default:
			if len(k.Runes) > 0 {
				m.search += string(k.Runes)
				m.jump(m.searchFrom, 1, true)
			}
		}
		m.clamp()
		return m, nil
	}

	if m.filtering {
		switch s {
		case "enter", "esc":
			m.filtering = false
		case "backspace":
			if r := []rune(m.filter); len(r) > 0 {
				m.filter = string(r[:len(r)-1])
			}
		default:
			if len(k.Runes) > 0 {
				m.filter += string(k.Runes)
			}
		}
		m.cursor, m.offset = 0, 0
		m.clamp()
		return m, nil
	}

	if m.mode == modeFlame && m.flameKey(s) {
		return m, nil
	}

	var cmd tea.Cmd

	switch s {
	case "ctrl+c", "q":
		if m.detail {
			m.detail = false
			return m, nil
		}
		return m, tea.Quit
	case "esc":
		m.detail = false
		m.filter, m.search = "", ""
	case "up":
		m.cursor--
	case "down":
		m.cursor++
	case "pgup":
		m.cursor -= m.visible()
	case "pgdown":
		m.cursor += m.visible()
	case "g", "home":
		m.cursor = 0
	case "G", "end":
		m.cursor = 1 << 30
	case " ":
		rows := m.rows()
		if m.cursor < len(rows) {
			m.toggleSel(rows[m.cursor].Members)
			m.cursor++
		}
	case "c": // select a whole subtree / group
		rows := m.rows()
		if m.cursor < len(rows) {
			m.toggleSel(rows[m.cursor].Subtree)
		}
	case "a":
		for _, p := range m.snap.Procs {
			if matches(p, strings.ToLower(m.filter)) {
				m.sel[p.PID] = true
			}
		}
	case "t":
		m.mode = (m.mode + 1) % 4
		m.flSel, m.flZoom = nil, nil
		m.cursor, m.offset = 0, 0
	case "right", "l":
		if rows := m.rows(); m.cursor < len(rows) {
			m.setOpen(rows[m.cursor], true)
		}
	case "left", "h":
		rows := m.rows()
		if m.cursor < len(rows) {
			r := rows[m.cursor]
			if !(r.Open && m.setOpen(r, false)) {
				for i := m.cursor - 1; i >= 0; i-- { // jump to parent row
					if rows[i].Depth < r.Depth {
						m.cursor = i
						break
					}
				}
			}
		}
	case "[": // collapse all
		for _, r := range m.rows() {
			m.setOpen(r, false)
		}
		m.cursor, m.offset = 0, 0
	case "]": // expand all
		if m.mode == modeApp {
			for _, r := range m.rows() {
				m.setOpen(r, true)
			}
		} else {
			m.closed = map[string]bool{}
		}
	case "u":
		m.sel = map[int]bool{}
	case "s":
		m.sortBy = (m.sortBy + 1) % 5
		m.cursor, m.offset = 0, 0
	case "/":
		m.searching, m.search, m.searchFrom = true, "", m.cursor
	case "f":
		m.filtering = true
	case "n":
		m.jump(m.cursor+1, 1, true)
	case "N":
		m.jump(m.cursor-1, -1, true)
	case "enter", "i":
		rows := m.rows()
		if m.cursor < len(rows) {
			r := rows[m.cursor]
			switch {
			case r.Proc == nil: // app group header: expand/collapse
				m.setOpen(r, !r.Open)
			default:
				m.detail = !m.detail
				m.detailGen++
				m.detailGone = false
				if m.detail {
					m.detailPID = r.Proc.PID
					m.cmdline = fullCommand(r.Proc.PID)
					cmd = samplePID(r.Proc.PID, r.Proc.Name, m.detailGen)
				}
			}
		}
	case "r":
		m.loading = true
		return m, rescan()
	case "x", "X", "p":
		act := map[string]string{"x": "term", "X": "kill", "p": "purge"}[s]
		c := &confirm{action: act}
		if act != "purge" {
			c.procs = m.targets()
			if len(c.procs) == 0 {
				return m, nil
			}
			c.worst, c.flags = assessTargets(c.procs, selfChain(m.snap))
		}
		m.conf = c
	}
	m.clamp()
	return m, cmd
}

func runConfirmed(c *confirm) tea.Cmd {
	return func() tea.Msg {
		if c.action == "purge" {
			text, err := purge()
			return doneMsg{text, err}
		}
		sig := syscall.SIGTERM
		if c.action == "kill" {
			sig = syscall.SIGKILL
		}
		var ok, fail int
		var firstErr error
		var freed int64
		for _, p := range c.procs {
			if err := signalProc(p.PID, sig); err != nil {
				fail++
				if firstErr == nil {
					firstErr = fmt.Errorf("pid %d (%s): %v", p.PID, p.Name, err)
				}
				continue
			}
			ok++
			freed += p.Swapped
		}
		text := fmt.Sprintf("sent %s to %d process(es), up to %s of swap/compressed memory to be freed", sig, ok, human(freed))
		if fail > 0 {
			return doneMsg{text, fmt.Errorf("%s; %d failed, first: %v", text, fail, firstErr)}
		}
		return doneMsg{text, nil}
	}
}

func bar(frac float64, width int) string {
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	n := int(frac*float64(width) + 0.5)
	st := sOK
	if frac > 0.85 {
		st = sBad
	} else if frac > 0.6 {
		st = sWarn
	}
	return st.Render(strings.Repeat("█", n)) + sDim.Render(strings.Repeat("░", width-n))
}

func trunc(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	if n <= 1 {
		return "…"
	}
	return string(r[:n-1]) + "…"
}

func (m model) View() string {
	var b strings.Builder
	b.WriteString(m.headerView())

	if m.detail {
		out := b.String() + m.detailView()
		if m.conf != nil {
			out += "\n" + m.confirmView()
		} else if m.status != "" {
			out += "\n" + trunc(m.status, m.w)
		}
		return out + "\n\n" + m.hintBar()
	}

	if m.mode == modeFlame {
		b.WriteString(m.flameView())
		if m.conf != nil {
			b.WriteString(m.confirmView() + "\n")
		} else if m.status != "" {
			st := sOK
			if m.statusBad {
				st = sBad
			}
			b.WriteString(st.Render(trunc(m.status, m.w)) + "\n")
		}
		return b.String() + "\n" + m.hintBar()
	}

	hdr := fmt.Sprintf("  %7s %-10s %10s %10s %10s  %-30s %s", "PID", "USER", "SWAPPED", "TOTAL", "FOOTPRINT", "NAME", "PATH")
	title := m.mode.String() + " view, sorted by " + m.sortBy.String()
	if m.filter != "" || m.filtering {
		title += "   filter: " + m.filter
		if m.filtering {
			title += "▏"
		}
	}
	b.WriteString(sDim.Render(title) + "\n")
	b.WriteString(sHead.Render(trunc(hdr, m.w)) + "\n")

	rows := m.rows()
	vis := m.visible()
	chain := selfChain(m.snap)
	if m.conf != nil { // the confirmation replaces the table so it cannot be missed
		box := m.confirmView()
		b.WriteString(box + "\n")
		for n := lipgloss.Height(box); n < vis; n++ {
			b.WriteString("\n")
		}
		rows = nil
	}
	if m.loading && len(rows) == 0 && m.conf == nil {
		b.WriteString(sDim.Render("scanning processes…") + "\n")
	}
	pathW := m.w - 2 - 7 - 1 - 10 - 1 - 10 - 1 - 10 - 1 - 10 - 2 - 30 - 1
	if pathW < 10 {
		pathW = 10
	}
	for i := m.offset; i < len(rows) && i < m.offset+vis; i++ {
		r := rows[i]
		mark := "  "
		hit := m.rowHit(r)
		if hit {
			mark = "◆ "
		}
		if r.Proc != nil && m.sel[r.Proc.PID] {
			mark = "● "
		} else if r.Proc == nil && allSelected(m.sel, r.Members) {
			mark = "● "
		}
		marker := "  "
		if r.HasKids {
			marker = "▸ "
			if r.Open {
				marker = "▾ "
			}
		}
		label := strings.Repeat("  ", r.Depth) + marker + r.Label
		if r.Proc == nil {
			label = fmt.Sprintf("%s (%d)", label, r.Count)
		} else if m.mode == modeTree && r.HasKids && !r.Open {
			label = fmt.Sprintf("%s (+%d)", label, r.Count-1)
		}
		pid, usr, own, tot, fp, path := "", "", "", "", "", ""
		if r.Proc != nil {
			pid, usr, fp, path = fmt.Sprint(r.Proc.PID), trunc(r.Proc.User, 10), human(r.Proc.Footprint), r.Proc.Path
			own = human(r.Own)
			if r.Ghost {
				own = "-"
			}
		}
		if m.mode != modeFlat && (r.HasKids || r.Proc == nil) {
			tot = human(r.Agg)
		}
		line := fmt.Sprintf("%s%7s %-10s %10s %10s %10s  %-30s %s", mark, pid, usr, own, tot, fp, trunc(label, 30), trunc(path, pathW))
		line = trunc(line, m.w)
		switch {
		case i == m.cursor:
			line = sCursor.Render(line)
		case hit:
			line = sMatch.Render(line)
		case r.Ghost:
			line = sDim.Render(line)
		case r.Proc != nil && riskOf(*r.Proc, chain).Level == riskCritical:
			line = sBad.Render(line)
		case r.Proc != nil && riskOf(*r.Proc, chain).Level == riskImportant:
			line = sWarn.Render(line)
		}
		b.WriteString(line + "\n")
	}
	for n := len(rows) - m.offset; n < vis; n++ {
		b.WriteString("\n")
	}

	b.WriteString("\n")
	switch {
	case m.conf != nil:
	case m.searching || m.search != "":
		b.WriteString(m.searchLine())
	case m.statusBad && m.status != "":
		b.WriteString(sBad.Render(trunc(m.status, m.w)))
	case m.loading:
		b.WriteString(sDim.Render("scanning…"))
	case m.status != "":
		b.WriteString(sOK.Render(trunc(m.status, m.w)))
	}
	b.WriteString("\n")
	b.WriteString(m.hintBar())
	return b.String()
}

func (m model) confirmView() string {
	c := m.conf
	w := m.w - 4
	if w < 40 {
		w = 40
	}
	if c.action == "purge" {
		return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("214")).Padding(0, 1).Width(w).
			Render(sWarn.Render("Run `purge`?") + "\nDrops the disk cache. It does NOT empty swap, and needs root.\n" + sDim.Render("y to confirm, any other key cancels"))
	}

	var sz int64
	var names []string
	for _, p := range c.procs {
		sz += p.Swapped
		names = append(names, fmt.Sprintf("%s[%d]", p.Name, p.PID))
	}
	sig := "SIGTERM (asks the process to quit)"
	if c.action == "kill" {
		sig = "SIGKILL (cannot be caught: unsaved work is lost)"
	}

	border, head := lipgloss.Color("240"), ""
	switch c.worst {
	case riskCritical:
		border, head = lipgloss.Color("196"), sBad.Render("⚠  CRITICAL SYSTEM PROCESS: this can log you out, freeze the screen or crash the Mac")
	case riskImportant:
		border, head = lipgloss.Color("214"), sWarn.Render("⚠  Important system process: killing it will disrupt your session")
	}

	var lines []string
	if head != "" {
		lines = append(lines, head, "")
	}
	lines = append(lines, fmt.Sprintf("Send %s to %d process(es), up to %s of swap:", sig, len(c.procs), human(sz)),
		sDim.Render(trunc(strings.Join(names, ", "), w*2-4)))
	if len(c.flags) > 0 {
		lines = append(lines, "")
		for i, f := range c.flags {
			if i == 4 {
				lines = append(lines, sDim.Render(fmt.Sprintf("  … and %d more flagged", len(c.flags)-4)))
				break
			}
			st := sWarn
			if f.R.Level == riskCritical {
				st = sBad
			}
			lines = append(lines, st.Render(fmt.Sprintf("  %s[%d]", f.P.Name, f.P.PID))+sDim.Render(" — "+f.R.Reason))
		}
	}
	lines = append(lines, "")
	if c.worst == riskCritical {
		lines = append(lines, sBad.Render("Type yes and press enter to continue (esc cancels): ")+c.typed+"▏")
	} else {
		lines = append(lines, sDim.Render("y to confirm, any other key cancels"))
	}
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(border).Padding(0, 1).Width(w).Render(strings.Join(lines, "\n"))
}

// boundProc finds the process the details view is bound to by PID, so it stays
// the same process when the list re-sorts, and uses its newest live sample.
func (m model) boundProc() (Proc, bool) {
	var p Proc
	found := false
	for _, q := range m.snap.Procs {
		if q.PID == m.detailPID {
			p, found = q, true
			break
		}
	}
	if !found {
		if q, ok := m.snap.All[m.detailPID]; ok {
			p, found = q, true
		}
	}
	if h := m.pidHist[m.detailPID]; found && len(h) > 0 {
		last := h[len(h)-1]
		p.Swapped, p.Footprint, p.RSS = last.Swapped, last.Footprint, last.RSS
	}
	return p, found
}

func (m model) detailView() string {
	p, ok := m.boundProc()
	if !ok {
		return sBad.Render("this process no longer exists") + "\n"
	}
	var b strings.Builder
	kv := func(k, v string) { b.WriteString(sHead.Render(fmt.Sprintf("%-11s", k)) + v + "\n") }
	b.WriteString(sTitle.Render(fmt.Sprintf("%s  (pid %d)", p.Name, p.PID)) + "\n\n")
	kv("user", p.User)
	kv("path", p.Path)
	kv("command", m.cmdline)
	kv("swapped", human(p.Swapped)+" (swapped out or held in the memory compressor)")
	kv("footprint", human(p.Footprint))
	kv("resident", human(p.RSS))
	if r := riskOf(p, selfChain(m.snap)); r.Level > riskNormal {
		st, tag := sWarn, "IMPORTANT"
		if r.Level == riskCritical {
			st, tag = sBad, "CRITICAL"
		}
		b.WriteString("\n" + st.Render("⚠ "+tag+": "+r.Reason) + "\n")
	}
	b.WriteString("\n" + m.processChart(p))
	if m.detailGone {
		b.WriteString(sBad.Render("this process has exited") + "\n")
	}
	b.WriteString("\n" + sHead.Render("where the swapped memory comes from") + "\n")
	for i, c := range p.Cats {
		if i >= 5 {
			break
		}
		b.WriteString(fmt.Sprintf("  %10s  %s\n", human(c.Swapped), c.Name))
	}
	b.WriteString("\n" + sDim.Render("macOS keeps swap in shared files, not per process: they live in the swapfile* files above and cannot be\nattributed to one file. Killing the process frees its pages at once; the OS shrinks the files later.") + "\n")
	return b.String()
}

func allSelected(sel map[int]bool, ps []Proc) bool {
	if len(ps) == 0 {
		return false
	}
	for _, p := range ps {
		if !sel[p.PID] {
			return false
		}
	}
	return true
}

var badge = [...]lipgloss.Style{
	lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("0")).Background(lipgloss.Color("42")).Padding(0, 1),
	lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("0")).Background(lipgloss.Color("214")).Padding(0, 1),
	lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("15")).Background(lipgloss.Color("196")).Padding(0, 1),
}

func rate(bps float64) string {
	if bps < 1 {
		return "0 B/s"
	}
	return human(int64(bps)) + "/s"
}

func kfmt(v float64) string {
	if v >= 1000 {
		return fmt.Sprintf("%.1fk", v/1000)
	}
	return fmt.Sprintf("%.0f", v)
}

// headerView is the five-line dashboard: verdict, CPU/RAM, swap and I/O, swap files, notices.
func (m model) headerView() string {
	var lines []string
	s, y := m.snap, m.sys
	pr := assess(y)

	lines = append(lines, sTitle.Render("swap-master")+"  "+badge[pr.Level].Render("PRESSURE "+pr.Label)+" "+sDim.Render(trunc(strings.Join(pr.Reasons, "; "), m.w-30)))

	if y.OK {
		lines = append(lines, fmt.Sprintf("CPU %s %3.0f%%  load %.1f/%d", bar(y.CPUBusy()/100, 12), y.CPUBusy(), y.Load1, y.Cores))
		lines = append(lines, ramLine(y, m.w))
	} else {
		lines = append(lines, sDim.Render("CPU / RAM  measuring…"))
	}

	frac := 0.0
	if s.Swap.Total > 0 {
		frac = float64(s.Swap.Used) / float64(s.Swap.Total)
	}
	io := ""
	if y.OK {
		io = fmt.Sprintf("   swap in %s  out %s   disk %s IOPS (r %s / w %s)",
			rate(y.SwapInBps), rate(y.SwapOutBps), kfmt(y.ReadIOPS+y.WriteIOPS), kfmt(y.ReadIOPS), kfmt(y.WriteIOPS))
	}
	lines = append(lines, fmt.Sprintf("Swap %s %s of %s (%.0f%%)%s", bar(frac, 12), human(s.Swap.Used), human(s.Swap.Total), frac*100, io))

	lines = append(lines, m.historyView())

	var fsz, tot int64
	for _, f := range s.Files {
		fsz += f.Size
	}
	for _, p := range s.Procs {
		tot += p.Swapped
	}
	dir := "-"
	if len(s.Files) > 0 {
		dir = s.Files[0].Path[:strings.LastIndex(s.Files[0].Path, "/")+1] + "swapfile*"
	}
	lines = append(lines, sDim.Render(trunc(fmt.Sprintf("%d swap files (%s, %s)   %d processes hold %s swapped or compressed", len(s.Files), dir, human(fsz), len(s.Procs), human(tot)), m.w)))
	if !s.Root && s.Total > 0 {
		lines = append(lines, sWarn.Render(trunc(fmt.Sprintf("not root: %d of %d processes (other users') cannot be inspected. Run with sudo for everything.", s.Skipped, s.Total), m.w)))
	}
	// a blank line between rows keeps them from visually merging
	return strings.Join(lines, "\n\n") + "\n"
}

// rowHit reports whether the row itself matches the active search.
func (m model) rowHit(r Row) bool {
	q := strings.ToLower(m.search)
	if q == "" {
		return false
	}
	if r.Proc != nil {
		return matches(*r.Proc, q)
	}
	return strings.Contains(strings.ToLower(r.Label), q)
}

// jump moves the cursor to the next matching row, starting at start and
// walking in dir (+1 / -1), wrapping around the list.
func (m *model) jump(start, dir int, inclusive bool) {
	rows := m.rows()
	n := len(rows)
	if n == 0 || m.search == "" {
		return
	}
	for k := 0; k < n; k++ {
		i := ((start+dir*k)%n + n) % n
		if m.rowHit(rows[i]) {
			m.cursor = i
			return
		}
	}
}

// searchLine is the footer while searching: query, position and any matches
// that are hidden inside collapsed rows.
func (m model) searchLine() string {
	q := strings.ToLower(m.search)
	rows := m.rows()
	total, pos, hidden := 0, 0, 0
	for i, r := range rows {
		if m.rowHit(r) {
			total++
			if i <= m.cursor {
				pos++
			}
		}
		if q != "" && r.HasKids && !r.Open {
			for _, p := range r.Subtree {
				if (r.Proc == nil || p.PID != r.Proc.PID) && matches(p, q) {
					hidden++
				}
			}
		}
	}
	cur := ""
	if m.searching {
		cur = "▏"
	}
	line := sTitle.Render("/"+m.search+cur) + "  "
	switch {
	case m.search == "":
		line += sDim.Render("type to search names, paths and pids")
	case total == 0 && hidden == 0:
		line += sBad.Render("no match")
	default:
		line += sDim.Render(fmt.Sprintf("match %d of %d", pos, total))
	}
	if hidden > 0 {
		line += sWarn.Render(fmt.Sprintf("  (+%d inside collapsed rows: press ] to expand all)", hidden))
	}
	return trunc(line, m.w*3)
}

// ramLine shows where memory really goes as one stacked bar. Cached files are
// drawn apart from "used": the OS fills spare RAM with cache on purpose and
// drops it the moment an app needs the space, so a full bar of cache is healthy.
func ramLine(y Sys, width int) string {
	type seg struct {
		name  string
		bytes int64
		color lipgloss.Color
	}
	segs := []seg{
		{"app", y.App, lipgloss.Color("75")},
		{"wired", y.Wired, lipgloss.Color("203")},
		{"compressed", y.Compressor, lipgloss.Color("177")},
		{"cache", y.Cached, lipgloss.Color("108")},
		{"free", y.Unused, lipgloss.Color("238")},
	}
	barW := 32
	if width < 120 {
		barW = 20
	}
	var b strings.Builder
	used := 0
	for i, s := range segs {
		n := 0
		if y.MemTotal > 0 {
			n = int(float64(s.bytes)/float64(y.MemTotal)*float64(barW) + 0.5)
		}
		if i == len(segs)-1 || used+n > barW {
			n = barW - used // the last segment takes the rounding remainder
		}
		if n < 0 {
			n = 0
		}
		used += n
		b.WriteString(lipgloss.NewStyle().Foreground(s.color).Render(strings.Repeat("█", n)))
	}
	var leg []string
	for _, s := range segs {
		leg = append(leg, lipgloss.NewStyle().Foreground(s.color).Render("■")+sDim.Render(fmt.Sprintf(" %s %s", s.name, human(s.bytes))))
	}
	return fmt.Sprintf("RAM %s %s of %s used  %s  %s", b.String(), human(y.MemUsed), human(y.MemTotal),
		strings.Join(leg, "  "), sDim.Render(fmt.Sprintf("(cache is reclaimable; %d%% available)", y.FreePct)))
}
