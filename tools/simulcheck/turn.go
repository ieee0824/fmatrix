//go:build !armprobe

package main

import "fmatrix/internal/depthplan"

type turnOrder struct {
	name  string
	calls []turnCall
	bands int
	// Volume and movement in complete rows of transformed B.
	reads, moves int
}

// Build dimension-only instructions. After every call the live B
// interval occupies the low end of the output in natural order.
// Across a band boundary only the promised prefix is carried over.
// The source of a move can partly occupy the new band's as-yet
// uninitialized output. Read it before writing the first product.
func planTurn(s depthplan.Shape, parts []depthplan.Turn, name string, reload bool) turnOrder {
	m, k, w := s.Rows, s.Inner, s.Cols
	v := turnOrder{name: name, bands: len(parts)}
	rem, prev, prevEnd, in := m, 0, 0, 0
	for i, b := range parts {
		if in != b.In || b.Rows < 1 || b.Rows > rem || b.Out < 0 || b.Out > k {
			panic("turn boundary")
		}
		rem -= b.Rows
		back := i%2 == 1
		// Once in its entirety, B can be addressed from either end.
		// Consume high addresses first in the last band, avoiding
		// any relocation of the shrinking prefix.
		if b.In == k && b.Out == 0 && i+1 == len(parts) {
			back = true
		}
		u := 0
		for step, d := range b.Depths {
			if d < 1 || d > k-u {
				panic("turn depth")
			}
			lo, hi := b.Window(k, u, d)
			at := u
			if back {
				lo, hi, at = k-hi, k-lo, k-u-d
			}
			if reload {
				lo, hi = at, at+d
			}
			c := turnCall{begin: rem, rows: b.Rows, d: d, at: at, lo: lo, hi: hi, add: step != 0}
			from, to := max(prev, lo), min(prevEnd, hi)
			if step == 0 {
				if back {
					from = max(from, k-b.In)
				} else {
					to = min(to, b.In)
				}
			}
			if !reload && from < to {
				c.old, c.offset, c.keep = from-prev, from-lo, to-from
				if c.old != c.offset {
					v.moves += c.keep
				}
			}
			if step == 0 && !reload && c.keep != b.In {
				panic("turn in")
			}
			live := int64(m-rem+hi-lo)*int64(w) + int64(d)*int64(b.Rows)
			if live > s.Words {
				panic("turn peak")
			}
			v.calls = append(v.calls, c)
			v.reads += hi - lo - c.keep
			u += d
			prev, prevEnd = lo, hi
		}
		if u != k {
			panic("turn coverage")
		}
		in = b.Out
	}
	saved := depthplan.Retained(parts)
	if reload {
		saved = 0
	}
	if rem != 0 || in != 0 || int64(v.reads) != int64(k)*int64(len(parts))-saved {
		panic("turn reuse")
	}
	return v
}

func turnBalanced(k int, bands []depthplan.Band) []depthplan.Turn {
	var out []depthplan.Turn
	for _, b := range bands {
		a := depthplan.Turn{Rows: b.Rows}
		rem := k
		for j := b.Calls; j > 0; j-- {
			d := 1 + (rem-1)/j
			a.Depths = append(a.Depths, d)
			rem -= d
		}
		out = append(out, a)
	}
	return out
}

// The sweep control keeps only the intersection of the last and
// first calls at each turn. Other schedules may keep additional
// terms that were or will be used in more distant calls.
func turnSweep(k int, bands []depthplan.Band) []depthplan.Turn {
	a := turnBalanced(k, bands)
	for i := 1; i < len(a); i++ {
		d := a[i-1].Depths
		keep := min(d[len(d)-1], a[i].Depths[0])
		a[i-1].Out, a[i].In = keep, keep
	}
	return a
}

func turnOrders(m, k, n int) []turnOrder {
	if n < 5 || n%5 != 0 {
		panic("turn width")
	}
	s := depthplan.Shape{Rows: m, Inner: k, Cols: 2 * n / 5, Words: int64(m) * int64(n)}
	best := depthplan.Calls(s.Shortest())
	ref := s.FewestBands(best)
	if best < 1 || len(ref) == 0 {
		panic("turn capacity")
	}
	cap := (s.Words - int64(m)*int64(s.Cols)) / (int64(m) + int64(s.Cols))
	if cap < 1 {
		panic("turn has no whole-band control")
	}
	q := s.Once(1 + (k-1)/int(min(int64(k), cap)))
	return []turnOrder{
		planTurn(s, q, "turn", false),
		planTurn(s, q, "reload", true),
		planTurn(s, turnSweep(k, ref), "sweep", false),
		planTurn(s, s.FixedCarry(turnBalanced(k, ref)), "fixed", false),
		planTurn(s, s.FlexibleCarry(ref, 1), "flex", false),
		planTurn(s, s.FlexibleCarry(s.FewestBands(best+1), 1), "extra", false),
	}
}
