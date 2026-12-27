package main

import (
	"math/bits"
	"slices"
)

// Objective of a 1-Lipschitz height, with leaves one higher than
// their parents. Any legal move raises total height by at most one.
func (g *layout) top(h []int) (int, []int) {
	level := make([]int, g.n)
	copy(level, h)
	for i := g.r; i < g.n; i++ {
		level[i] = 1 + h[g.owner[i]]
	}
	target := make([]int, g.n)
	for i := range target {
		target[i] = i
	}
	slices.SortFunc(target, func(i, j int) int {
		if level[i] == level[j] {
			return i - j
		}
		return level[j] - level[i]
	})
	target = target[:g.r]
	score := 0
	for i, v := range target {
		score += level[v] - h[i]
	}
	return score, target
}

// The first four points suffice to certify D<=2r-2 for the layouts
// in this example. Check the preconditions too. The worst-case witness
// below is separate and never inferred from the certificate alone.
func (g *layout) four() int {
	deficit := 0
	for i, a := range g.adj {
		d := bits.OnesCount64(a) - g.leaves[i]
		if d < 0 {
			panic("surplus not covered")
		}
		deficit += d
	}
	if deficit > 2 || g.n < 2*g.r {
		panic("outside four-point scope")
	}
	total := 0
	var scan func(int, int, int, uint64)
	scan = func(start, width, leaves int, near uint64) {
		if width > 0 {
			total++
			if min(g.r, leaves) > width+bits.OnesCount64(near)-2 {
				panic("four-point obstruction")
			}
		}
		if width < 4 {
			for i := start; i < g.r; i++ {
				scan(i+1, width+1, leaves+g.leaves[i], near|bit(i)|g.adj[i])
			}
		}
	}
	scan(0, 0, 0, 0)
	return total
}

// In the star with q leaves removed from the centre, the maximum can
// be reached by making floor((q+1)/2) peripheral roots high. In the
// other examples a single root suffices.
func (g *layout) witness(kind string) (int, []int) {
	best := -1
	var winner []int
	for i := range g.r {
		h := make([]int, g.r)
		for j := range g.r {
			if j == i {
				h[j] = 2
			} else if g.adj[i]&bit(j) != 0 {
				h[j] = 1
			}
		}
		v, t := g.top(h)
		if v > best {
			best, winner = v, t
		}
	}
	want := 2*g.r - 2
	if kind == "star" {
		want--
	}
	if want != best {
		panic("lower certificate did not meet upper")
	}
	return best, winner
}

// Independent D from the maximum over all top sets of roots. For each
// top set C choose the minimum number of extra middle roots needed to
// have r-|C| leaves at middle roots or higher. Exponential in r, not n.
func (g *layout) allCenters() int {
	order := make([]int, g.r)
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(a, b int) int { return g.leaves[b] - g.leaves[a] })
	best := 0
	for c := uint64(0); c < bit(g.r); c++ {
		near, leaves := c, 0
		for m := c; m != 0; m &= m - 1 {
			i := bits.TrailingZeros64(m)
			near |= g.adj[i]
			leaves += g.leaves[i]
		}
		gap := g.r - bits.OnesCount64(c)
		for m := near; m != 0; m &= m - 1 {
			gap -= g.leaves[bits.TrailingZeros64(m)]
		}
		cost := bits.OnesCount64(near) + bits.OnesCount64(c)
		if gap > 0 {
			for _, j := range order {
				if near&bit(j) != 0 {
					continue
				}
				cost++
				gap -= g.leaves[j]
				if gap <= 0 {
					break
				}
			}
		}
		if gap > 0 {
			panic("fewer leaves than roots")
		}
		best = max(best, 2*g.r+min(g.r, leaves)-cost)
	}
	return best
}
