// Command portfolio checks the common-interval race independently of factorgrid.
// It uses dense, zero-extended vectors as wire names and scans dormant gates.
// The event counters describe the price model, not the running time of this oracle.
package main

import (
	"maps"
	"slices"
)

const maxColumns = 48

type vector [maxColumns]int64

type span struct {
	l, r int
}

type split struct {
	l, t, r int
}

type tree struct {
	span
	left, right *tree
}

func leaf(j int) *tree {
	return &tree{span: span{j, j + 1}}
}

func join(a, b *tree) *tree {
	if a == nil {
		return b
	}
	check(a.r == b.l, "unordered children")
	return &tree{span{a.l, b.r}, a, b}
}

func check(ok bool, why string) {
	if !ok {
		panic(why)
	}
}

// The children of a common interval are the largest proper common intervals.
// Stop at each of them and record the local splits in postorder.
type parts map[span][]split

func decompose(ts []*tree) (map[span]bool, []span, []parts) {
	count := make(map[span]int)
	var intervals []span
	var visit func(*tree)
	visit = func(u *tree) {
		if u.left == nil {
			return
		}
		visit(u.left)
		visit(u.right)
		count[u.span]++
		if count[u.span] == len(ts) {
			intervals = append(intervals, u.span)
		}
	}
	for _, t := range ts {
		check(t.span == ts[0].span, "different domains")
		visit(t)
	}
	common := make(map[span]bool)
	for _, s := range intervals {
		common[s] = true
	}
	ps := make([]parts, len(ts))
	for i, t := range ts {
		ps[i] = divide(t, common)
	}
	return common, intervals, ps
}

func divide(root *tree, common map[span]bool) parts {
	p := make(parts)
	var walk func(*tree, span)
	walk = func(u *tree, zone span) {
		if u.left == nil {
			return
		}
		if common[u.span] {
			zone = u.span
		}
		walk(u.left, zone)
		walk(u.right, zone)
		p[zone] = append(p[zone], split{u.l, u.left.r, u.r})
	}
	walk(root, root.span)
	return p
}

// A full tree is allowed exactly when it kept all common intervals and
// its local split list at each of them came from some library member.
func allowed(p parts, library []parts) bool {
	if len(p) != len(library[0]) {
		return false
	}
	for zone := range library[0] {
		ok := false
		for _, q := range library {
			if slices.Equal(p[zone], q[zone]) {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	return true
}

// normal returns v and sign such that the restricted row is sign*v.
// The first coefficient other than 0 or MinInt64 decides its orientation.
func normal(row vector, l, r int) (vector, int64) {
	var v vector
	sign := int64(1)
	for _, c := range row[l:r] {
		if c != -c {
			if c < 0 {
				sign = -1
			}
			break
		}
	}
	for j := l; j < r; j++ {
		v[j] = sign * row[j]
	}
	return v, sign
}

type gate struct {
	a, b, out vector
	sa, sb    int64
}

type plan struct {
	gates       []gate
	need, exits map[vector]bool
}

func compile(rows []vector, zone span, splits []split) plan {
	p := plan{need: make(map[vector]bool), exits: make(map[vector]bool)}
	born := make(map[vector]bool)
	for _, e := range splits {
		for _, row := range rows {
			a, sa := normal(row, e.l, e.t)
			b, sb := normal(row, e.t, e.r)
			if a == (vector{}) || b == (vector{}) {
				continue // structurally unary, including at the zone root
			}
			out, sc := normal(row, e.l, e.r)
			if born[out] {
				continue
			}
			if !born[a] {
				p.need[a] = true
			}
			if !born[b] {
				p.need[b] = true
			}
			p.gates = append(p.gates, gate{a, b, out, sa * sc, sb * sc})
			born[out] = true
		}
	}
	for _, row := range rows {
		out, _ := normal(row, zone.l, zone.r)
		if born[out] {
			// This can also be an internal operand in a different row.
			p.exits[out] = true
		}
	}
	return p
}

type values map[vector]int64

type walker struct {
	plan
	input, local values
	index, debt  int
	paid         int
	left, right  int64
}

func (w *walker) read(id vector) int64 {
	if w.need[id] {
		v, ok := w.input[id]
		check(ok, "unknown external wire")
		return v
	}
	return w.local[id]
}

// Prepare the next paid event without charging it. A free finish must be
// checked for every candidate before any candidate starts the next tick.
func (w *walker) done() bool {
	for w.debt == 0 && w.index < len(w.gates) {
		g := w.gates[w.index]
		w.left = g.sa * w.read(g.a)
		w.right = g.sb * w.read(g.b)
		switch {
		case w.left == 0 && w.right == 0:
			w.index++
		case w.left == 0 || w.right == 0:
			w.debt = 1
		default:
			w.debt = 3
		}
	}
	return w.debt == 0
}

func (w *walker) pay() {
	check(w.debt > 0, "unpaid step missing")
	w.debt--
	w.paid++
	if w.debt == 0 {
		y := w.left
		if y == 0 {
			y = w.right
		} else if w.right != 0 {
			y += w.right
		}
		w.local[w.gates[w.index].out] = y
		w.index++
	}
}

// All contestants see the same committed input. Only a winner can commit.
func race(ws []walker) (winner, ticks int) {
	for {
		for i := range ws {
			if ws[i].done() {
				return i, ticks
			}
		}
		for i := range ws {
			ws[i].pay()
		}
		ticks++
	}
}

// Each active input wire must traverse all its external edges. Count each
// distinct gate operand once. Production plans could store these list lengths.
func lower(w *walker) int {
	n := 0
	for _, g := range w.gates {
		if w.need[g.a] && w.input[g.a] != 0 {
			n++
		}
		if w.need[g.b] && w.input[g.b] != 0 {
			n++
		}
	}
	return n
}

// Delay a candidate until its lower bound. At threshold t, finish checking
// older candidates before admitting newcomers with lower bound exactly t.
func delayed(ws []walker, keep []bool) (winner, ticks int) {
	bounds := make([]int, len(ws))
	for i := range ws {
		bounds[i] = lower(&ws[i])
	}
	for t := 0; ; t++ {
		for phase := 0; phase < 2; phase++ {
			for i := range ws {
				if !keep[i] || bounds[i] > t || (phase == 0) != (bounds[i] < t) {
					continue
				}
				w := &ws[i]
				for w.paid < t {
					check(!w.done(), "invalid lower bound")
					w.pay()
				}
				if w.done() {
					return i, t
				}
			}
		}
	}
}

type result struct {
	price, trials, pruned, bundles int
	choices                        parts
}

func evaluate(rows []vector, x vector, d int, order []span, library []parts) result {
	shared := make(values)
	for _, row := range rows {
		for j := 0; j < d; j++ {
			if row[j] != 0 {
				id, _ := normal(row, j, j+1)
				shared[id] = id[j] * x[j]
			}
		}
	}
	r := result{choices: make(parts)}
	for _, zone := range order {
		ws := make([]walker, len(library))
		for i, p := range library {
			ws[i] = walker{plan: compile(rows, zone, p[zone]), input: shared, local: make(values)}
			check(maps.Equal(ws[i].need, ws[0].need), "input bundles depend on choice")
			check(maps.Equal(ws[i].exits, ws[0].exits), "exit set depends on choice")
		}
		live := 0
		for id := range ws[0].need {
			y, ok := shared[id]
			check(ok, "input bypass was lost")
			if y != 0 {
				live++
			}
		}
		alt := make([]walker, len(ws))
		keep := make([]bool, len(ws))
		for i := range ws {
			alt[i] = walker{plan: ws[i].plan, input: shared, local: make(values)}
			keep[i] = i == 0 || !slices.Equal(library[i][zone], library[0][zone])
		}
		i, ticks := race(ws)
		j, threshold := delayed(alt, keep)
		check(ticks == threshold, "delayed race lost optimum")
		for _, w := range alt {
			check(w.paid <= ticks, "delayed race overspent")
			r.pruned += w.paid
		}
		check(live <= ticks, "too many active bundles")
		r.bundles += live
		r.price += ticks
		for _, w := range ws {
			check(w.paid == ticks, "race lost lockstep")
			r.trials += w.paid
		}
		r.choices[zone] = library[i][zone]
		for id := range ws[i].exits {
			_, exists := shared[id]
			check(!exists, "wire published twice")
			y := ws[i].local[id]
			check(alt[j].local[id] == y, "delayed race changed exit")
			check(y == dot(id, x, 0, d), "wrong exit")
			shared[id] = y
		}
	}
	for _, row := range rows {
		id, sign := normal(row, 0, d)
		y, ok := shared[id]
		check(ok || id == (vector{}), "missing output")
		check(sign*y == dot(row, x, 0, d), "wrong product")
	}
	return r
}
