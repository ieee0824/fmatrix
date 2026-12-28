package booksearch

import "math/bits"

// Keep birth-time upper bounds, indexed by creation ID, never by a recycled
// slot. Each orientation records only pairs which could match at least 3
// times. Consumption can only remove rows from an existing term.
type neighbors struct {
	plus, minus [logical / 64]uint64
}

type neighborhood [logical]neighbors

func (g *neighborhood) link(x, y, s, t int) {
	if s >= 3 {
		g[x].plus[y/64] |= 1 << uint(y&63)
		g[y].plus[x/64] |= 1 << uint(x&63)
	}
	if t >= 3 {
		g[x].minus[y/64] |= 1 << uint(y&63)
		g[y].minus[x/64] |= 1 << uint(x&63)
	}
}

// Every row of z contains both x and y before their consumption. A third
// term can have a frequent orientation with z only if it had a compatible
// frequent orientation with each input. Surviving x and y themselves have
// disjoint support from z, so no self-edge is needed.
func (w *Workspace) screened(g *neighborhood, x, y, z int, minus bool) {
	g[z] = neighbors{}
	a, b := &g[x], &g[y]
	same, opposite := &b.plus, &b.minus
	if minus {
		same, opposite = opposite, same
	}
	c := w.column(w.terms[z].slot)
	for j := 0; j <= (z-1)/64; j++ {
		set := a.plus[j]&same[j] | a.minus[j]&opposite[j]
		for set != 0 {
			i := j*64 + bits.TrailingZeros64(set)
			set &= set - 1
			u := w.terms[i]
			if u.count < 3 {
				continue
			}
			s, t := scores(w.column(u.slot), c)
			w.stats.Extensions++
			f := max(s, t)
			if f >= 3 {
				g.link(i, z, s, t)
				w.insert(key(i, z, f), false)
			}
		}
	}
}
