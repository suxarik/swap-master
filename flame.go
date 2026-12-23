package main

import (
	"fmt"
	"sort"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// fnode is one block of the flame graph: all swap > app > process > memory category.
type fnode struct {
	label string
	kind  string // "all", "app", "process", "category"
	val   int64  // swapped bytes
	kids  []*fnode
	procs []Proc // processes to act on when this block is killed (none for categories)
	proc  *Proc
}

func (n *fnode) at(path []int) *fnode {
	cur := n
	for _, i := range path {
		if i < 0 || i >= len(cur.kids) {
			return nil
		}
		cur = cur.kids[i]
	}
	return cur
}

// buildFlame groups the snapshot into a tree whose widths are swapped bytes.
func buildFlame(s Snapshot, filter string) *fnode {
	f := strings.ToLower(filter)
	apps := map[string][]Proc{}
	for _, p := range s.Procs {
		if p.Swapped > 0 && matches(p, f) {
			apps[p.App] = append(apps[p.App], p)
		}
	}
	root := &fnode{label: "all swapped memory", kind: "all"}
	for name, ps := range apps {
		a := &fnode{label: name, kind: "app", procs: ps}
		sort.Slice(ps, func(i, j int) bool { return ps[i].Swapped > ps[j].Swapped })
		for i := range ps {
			p := ps[i]
			pn := &fnode{label: fmt.Sprintf("%s[%d]", p.Name, p.PID), kind: "process", val: p.Swapped, procs: []Proc{p}, proc: &p}
			for _, c := range p.Cats {
				pn.kids = append(pn.kids, &fnode{label: c.Name, kind: "category", val: c.Swapped})
			}
			a.kids = append(a.kids, pn)
			a.val += p.Swapped
		}
		root.kids = append(root.kids, a)
		root.val += a.val
		root.procs = append(root.procs, ps...)
	}
	sort.Slice(root.kids, func(i, j int) bool { return root.kids[i].val > root.kids[j].val })
	return root
}

type seg struct {
	x, w int
	n    *fnode
	path []int
}

const flameLevels = 4

// layout assigns every block an x range on its level; width is proportional to bytes.
func layout(n *fnode, level, x, w int, path []int, out *[][]seg) {
	if level >= flameLevels || w < 1 {
		return
	}
	(*out)[level] = append((*out)[level], seg{x, w, n, append([]int(nil), path...)})
	if n.val <= 0 {
		return
	}
	var cum int64
	for i, k := range n.kids {
		x1 := x + int(float64(cum)/float64(n.val)*float64(w)+0.5)
		cum += k.val
		x2 := x + int(float64(cum)/float64(n.val)*float64(w)+0.5)
		if x2-x1 < 1 {
			continue
		}
		layout(k, level+1, x1, x2-x1, append(append([]int(nil), path...), i), out)
	}
}

// pairs of (bright, dim) 256-colour backgrounds, one hue per application.
var flamePalette = [][2]string{
	{"75", "69"}, {"114", "71"}, {"215", "172"}, {"183", "140"},
	{"210", "167"}, {"186", "143"}, {"80", "37"}, {"222", "178"},
}

func flameColor(sg seg, level int) lipgloss.Color {
	if len(sg.path) == 0 {
		return lipgloss.Color("245")
	}
	p := flamePalette[sg.path[0]%len(flamePalette)]
	return lipgloss.Color(p[level%2])
}

func fitLabel(label, size string, w int) string {
	if w < 3 {
		return ""
	}
	full := label + " " + size
	if len([]rune(full)) <= w-1 {
		return full
	}
	return trunc(label, w-1)
}

func samePath(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// labels names the blocks along path, so a position can be found again after the
// blocks are re-sorted by a refresh.
func (n *fnode) labels(path []int) []string {
	var out []string
	cur := n
	for _, i := range path {
		if cur == nil || i < 0 || i >= len(cur.kids) {
			break
		}
		cur = cur.kids[i]
		out = append(out, cur.label)
	}
	return out
}

// resolve is the inverse of labels. A block that is gone ends the path there.
func (n *fnode) resolve(labels []string) []int {
	var path []int
	cur := n
	for _, l := range labels {
		found := false
		for i, k := range cur.kids {
			if k.label == l {
				path, cur, found = append(path, i), k, true
				break
			}
		}
		if !found {
			break
		}
	}
	return path
}

// flameMark remembers the zoom and the selection by name; flameRestore puts them back
// on the same blocks after the snapshot changed.
func (m model) flameMark() (zoom, sel []string) {
	if m.mode != modeFlame {
		return nil, nil
	}
	root := buildFlame(m.snap, m.filter)
	zoom = root.labels(m.flZoom)
	if view := root.at(m.flZoom); view != nil {
		sel = view.labels(m.flSel)
	}
	return zoom, sel
}

func (m *model) flameRestore(zoom, sel []string) {
	if m.mode != modeFlame || (len(zoom) == 0 && len(sel) == 0) {
		return
	}
	root := buildFlame(m.snap, m.filter)
	m.flZoom = root.resolve(zoom)
	m.flSel = nil
	if view := root.at(m.flZoom); view != nil {
		m.flSel = view.resolve(sel)
	}
}

// flameRoot returns the zoomed root and the path to the selection, repairing
// stale paths after a rescan.
func (m *model) flameRoot() (*fnode, *fnode) {
	root := buildFlame(m.snap, m.filter)
	view := root.at(m.flZoom)
	if view == nil {
		m.flZoom = nil
		view = root
	}
	if view.at(m.flSel) == nil {
		m.flSel = nil
	}
	return view, view.at(m.flSel)
}

// flameView draws the icicle graph, one block per line with a blank line between levels.
func (m model) flameView() string {
	view, sel := m.flameRoot()
	var b strings.Builder
	title := "flame view"
	if len(m.flZoom) > 0 {
		title += "  ›  zoomed into " + view.label
	}
	b.WriteString(sDim.Render(title+": width = swapped bytes. Levels: all › app › process › memory category") + "\n\n")
	if view.val == 0 {
		b.WriteString(sDim.Render("nothing swapped to draw") + "\n")
		return b.String()
	}

	w := m.w
	if w < 20 {
		w = 20
	}
	levels := make([][]seg, flameLevels)
	layout(view, 0, 0, w, nil, &levels)

	for lv, segs := range levels {
		if len(segs) == 0 {
			break
		}
		sort.Slice(segs, func(i, j int) bool { return segs[i].x < segs[j].x })
		cur := 0
		var line strings.Builder
		for _, sg := range segs {
			if sg.x > cur {
				line.WriteString(strings.Repeat(" ", sg.x-cur))
			}
			text := fitLabel(sg.n.label, human(sg.n.val), sg.w)
			body := sg.w
			if sg.w > 1 {
				body = sg.w - 1 // keep one column free as a gap between blocks
			}
			cell := fmt.Sprintf("%-*s", body, trunc(text, body))
			st := lipgloss.NewStyle().Foreground(lipgloss.Color("0")).Background(flameColor(sg, lv))
			if sel != nil && samePath(sg.path, m.flSel) {
				st = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("15")).Background(lipgloss.Color("0")).Underline(true)
			}
			line.WriteString(st.Render(cell))
			if sg.w > 1 {
				line.WriteString(" ")
			}
			cur = sg.x + sg.w
		}
		b.WriteString(line.String() + "\n\n")
	}

	// details of the selected block
	if sel == nil {
		b.WriteString(sDim.Render("↓ select a block, then ←→ to move between neighbours") + "\n")
		return b.String()
	}
	pct := 100 * float64(sel.val) / float64(view.val)
	line := fmt.Sprintf("%s  %s  (%.1f%% of this view)", sTitle.Render(sel.label), human(sel.val), pct)
	b.WriteString(line + "\n")
	switch sel.kind {
	case "app":
		b.WriteString(sDim.Render(fmt.Sprintf("application with %d process(es); x / X act on all of them", len(sel.procs))) + "\n")
	case "process":
		p := sel.proc
		b.WriteString(sDim.Render(fmt.Sprintf("pid %d  user %s  %s", p.PID, p.User, p.Path)) + "\n")
	case "category":
		b.WriteString(sDim.Render("memory category inside the process above; it cannot be killed on its own, select the process") + "\n")
	default:
		b.WriteString(sDim.Render(fmt.Sprintf("%d process(es) in total", len(sel.procs))) + "\n")
	}
	return b.String()
}

// flameTargets are the processes the selected block stands for.
func (m *model) flameTargets() []Proc {
	_, sel := m.flameRoot()
	if sel == nil {
		return nil
	}
	return sel.procs
}

// flameKey handles navigation in the flame view; it reports whether it used the key.
func (m *model) flameKey(s string) bool {
	view, sel := m.flameRoot()
	switch s {
	case "left", "h", "right", "l":
		if len(m.flSel) == 0 {
			return true
		}
		d := 1
		if s == "left" || s == "h" {
			d = -1
		}
		parent := view.at(m.flSel[:len(m.flSel)-1])
		i := m.flSel[len(m.flSel)-1] + d
		if parent != nil && i >= 0 && i < len(parent.kids) {
			m.flSel = append(append([]int(nil), m.flSel[:len(m.flSel)-1]...), i)
		}
	case "down", "j":
		if sel == nil {
			sel = view
		}
		if len(sel.kids) > 0 {
			m.flSel = append(append([]int(nil), m.flSel...), 0)
		}
	case "up", "k":
		if len(m.flSel) > 0 {
			m.flSel = m.flSel[:len(m.flSel)-1]
		}
	case "enter": // zoom into the selected block
		if sel != nil && len(m.flSel) > 0 && len(sel.kids) > 0 {
			m.flZoom = append(append([]int(nil), m.flZoom...), m.flSel...)
			m.flSel = nil
		}
	case "esc", "backspace": // zoom out
		switch {
		case len(m.flZoom) > 0:
			m.flZoom = m.flZoom[:len(m.flZoom)-1]
			m.flSel = nil
		case len(m.flSel) > 0:
			m.flSel = nil
		}
	default:
		return false
	}
	return true
}
