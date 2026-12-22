package main

import (
	"fmt"
	"sort"
	"strings"
)

type viewMode int

const (
	modeFlat viewMode = iota
	modeTree
	modeApp
	modeFlame
)

func (v viewMode) String() string { return [...]string{"flat", "tree", "by app", "flame"}[v] }

// Row is one displayed line: a process, or an application group header.
type Row struct {
	Proc    *Proc  // nil for an app group header
	Key     string // "p<pid>" or "a<app>"
	Depth   int
	Label   string
	Own     int64  // swapped bytes of this process alone
	Agg     int64  // swapped bytes of the row with everything under it
	Count   int    // processes under the row
	Members []Proc // what x/X/space act on
	Subtree []Proc // node plus descendants (tree) or the group (app)
	HasKids bool
	Open    bool
	Ghost   bool // shown only because a child has swap
}

func metric(p Proc, k sortKey) int64 {
	if k == sortSwap && p.Pending && p.Swapped == 0 {
		return p.RSS / 16 // not measured yet: order by size until the real number arrives
	}
	switch k {
	case sortFootprint:
		return p.Footprint
	case sortRSS:
		return p.RSS
	}
	return p.Swapped
}

func matches(p Proc, f string) bool {
	return f == "" || strings.Contains(strings.ToLower(p.Name+" "+p.Path+" "+p.App+" "+fmt.Sprint(p.PID)), f)
}

func less(k sortKey, nameA, nameB string, pidA, pidB int, mA, mB int64) bool {
	switch k {
	case sortPID:
		return pidA < pidB
	case sortName:
		return strings.ToLower(nameA) < strings.ToLower(nameB)
	}
	if mA != mB {
		return mA > mB
	}
	return pidA < pidB // deterministic, so equal rows never flicker between frames
}

// buildRows turns a snapshot into display rows for the chosen mode.
// closed holds collapsed tree nodes; open holds expanded app groups.
func buildRows(s Snapshot, mode viewMode, filter string, sk sortKey, closed, open map[string]bool) []Row {
	f := strings.ToLower(filter)
	var procs []Proc
	for _, p := range s.Procs {
		if matches(p, f) {
			procs = append(procs, p)
		}
	}

	switch mode {
	case modeApp:
		return appRows(procs, sk, open)
	case modeTree:
		return treeRows(s, procs, sk, closed)
	}

	sort.SliceStable(procs, func(i, j int) bool {
		a, b := procs[i], procs[j]
		return less(sk, a.Name, b.Name, a.PID, b.PID, metric(a, sk), metric(b, sk))
	})
	rows := make([]Row, 0, len(procs))
	for i := range procs {
		p := procs[i]
		rows = append(rows, Row{Proc: &procs[i], Key: fmt.Sprint("p", p.PID), Label: p.Name, Own: p.Swapped, Agg: p.Swapped, Count: 1, Members: []Proc{p}, Subtree: []Proc{p}})
	}
	return rows
}

func appRows(procs []Proc, sk sortKey, open map[string]bool) []Row {
	groups := map[string][]Proc{}
	for _, p := range procs {
		groups[p.App] = append(groups[p.App], p)
	}
	type g struct {
		name   string
		procs  []Proc
		agg    int64
		minPID int
	}
	var gs []g
	for name, ps := range groups {
		x := g{name: name, procs: ps, minPID: 1 << 30}
		for _, p := range ps {
			x.agg += metric(p, sk)
			if p.PID < x.minPID {
				x.minPID = p.PID
			}
		}
		sort.SliceStable(x.procs, func(i, j int) bool {
			a, b := x.procs[i], x.procs[j]
			return less(sk, a.Name, b.Name, a.PID, b.PID, metric(a, sk), metric(b, sk))
		})
		gs = append(gs, x)
	}
	sort.SliceStable(gs, func(i, j int) bool {
		return less(sk, gs[i].name, gs[j].name, gs[i].minPID, gs[j].minPID, gs[i].agg, gs[j].agg)
	})
	var rows []Row
	for _, x := range gs {
		key := "a" + x.name
		var swapped int64
		for _, p := range x.procs {
			swapped += p.Swapped
		}
		hdr := Row{Key: key, Label: x.name, Agg: swapped, Count: len(x.procs), Members: x.procs, Subtree: x.procs, HasKids: len(x.procs) > 1, Open: open[key]}
		if len(x.procs) == 1 { // a single process needs no group
			p := x.procs[0]
			rows = append(rows, Row{Proc: &x.procs[0], Key: fmt.Sprint("p", p.PID), Label: p.Name, Own: p.Swapped, Agg: p.Swapped, Count: 1, Members: []Proc{p}, Subtree: []Proc{p}})
			continue
		}
		rows = append(rows, hdr)
		if hdr.Open {
			for i := range x.procs {
				p := x.procs[i]
				rows = append(rows, Row{Proc: &x.procs[i], Key: fmt.Sprint("p", p.PID), Depth: 1, Label: p.Name, Own: p.Swapped, Agg: p.Swapped, Count: 1, Members: []Proc{p}, Subtree: []Proc{p}})
			}
		}
	}
	return rows
}

type node struct {
	p     Proc
	ghost bool
	kids  []*node
	agg   int64
	count int
}

func treeRows(s Snapshot, procs []Proc, sk sortKey, closed map[string]bool) []Row {
	nodes := map[int]*node{}
	get := func(p Proc, ghost bool) *node {
		if n, ok := nodes[p.PID]; ok {
			return n
		}
		n := &node{p: p, ghost: ghost}
		nodes[p.PID] = n
		return n
	}
	for _, p := range procs {
		get(p, false).ghost = false
	}
	// add every ancestor (except launchd and below) so matches keep their context
	for _, p := range procs {
		cur := p
		for cur.PPID > 1 {
			par, ok := s.All[cur.PPID]
			if !ok {
				break
			}
			if _, seen := nodes[par.PID]; seen {
				break
			}
			get(par, true)
			cur = par
		}
	}
	var roots []*node
	for _, n := range nodes {
		if par, ok := nodes[n.p.PPID]; ok && n.p.PPID > 1 && par != n {
			par.kids = append(par.kids, n)
		} else {
			roots = append(roots, n)
		}
	}
	var agg func(n *node)
	agg = func(n *node) {
		n.agg, n.count = metric(n.p, sk), 1
		for _, k := range n.kids {
			agg(k)
			n.agg += k.agg
			n.count += k.count
		}
		sort.SliceStable(n.kids, func(i, j int) bool {
			a, b := n.kids[i], n.kids[j]
			return less(sk, a.p.Name, b.p.Name, a.p.PID, b.p.PID, a.agg, b.agg)
		})
	}
	for _, r := range roots {
		agg(r)
	}
	sort.SliceStable(roots, func(i, j int) bool {
		a, b := roots[i], roots[j]
		return less(sk, a.p.Name, b.p.Name, a.p.PID, b.p.PID, a.agg, b.agg)
	})

	var rows []Row
	var walk func(n *node, depth int)
	collect := func(n *node) []Proc {
		var out []Proc
		var rec func(*node)
		rec = func(x *node) {
			if !x.ghost || x == n {
				out = append(out, x.p)
			}
			for _, k := range x.kids {
				rec(k)
			}
		}
		rec(n)
		return out
	}
	walk = func(n *node, depth int) {
		key := fmt.Sprint("p", n.p.PID)
		p := n.p
		var total int64
		for _, q := range collect(n) {
			total += q.Swapped
		}
		rows = append(rows, Row{Proc: &p, Key: key, Depth: depth, Label: p.Name, Own: p.Swapped, Agg: total, Count: n.count,
			Members: []Proc{p}, Subtree: collect(n), HasKids: len(n.kids) > 0, Open: !closed[key], Ghost: n.ghost})
		if closed[key] {
			return
		}
		for _, k := range n.kids {
			walk(k, depth+1)
		}
	}
	for _, r := range roots {
		walk(r, 0)
	}
	return rows
}
