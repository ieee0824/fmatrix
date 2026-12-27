package main

import "math/bits"

// Height -dist(.,C) on the core and one more at each pendant blue.
// Each term j loses shortage[j] from an ideal sum of r heights equal to
// 1, then recovers one per leaf in ball[j] up to that shortage.
type cone struct {
	ball     [maxRed]uint32
	shortage [maxRed]uint8
	count    int
	budget   int
}

func (g *graph) cone(c uint32, r int) cone {
	var v cone
	red := prefix(r)
	prior := 0
	dsum := 0
	for {
		if prior < r {
			v.ball[v.count] = c
			v.shortage[v.count] = uint8(r - prior)
			v.budget += r - prior
			v.count++
		}
		dsum += bits.OnesCount32(red &^ c)
		prior = bits.OnesCount32(c)
		if prior >= r && red&^c == 0 {
			break
		}
		c |= g.neighbours(c)
	}
	v.budget += r - 2 - dsum
	return v
}

// A cap is at most r-1: an anchor with r leaves could be the centre
// of r targets with cost at least r+(r-1). Bit planes permit rapid
// addition over an arbitrary subset of the at most 20 anchors.
type caps [4]uint32

func (x *caps) sum(m uint32) int {
	return bits.OnesCount32(x[0]&m) + 2*bits.OnesCount32(x[1]&m) + 4*bits.OnesCount32(x[2]&m) + 8*bits.OnesCount32(x[3]&m)
}
func (x *caps) set(i, n int) {
	bit := uint32(1) << i
	for k := range x {
		x[k] &^= bit
		if n&(1<<k) != 0 {
			x[k] |= bit
		}
	}
}

// With fixed leaf quota L and upper bounds u, Y(B) is at least
// L-u(complement B). The bounds are valid together, since all balls
// are nested. Find an upper bound on Y(B_j) by asking for x leaves
// on B_j: that also puts x in every larger ball.
func (v *cone) fits(u *caps, total, quota int) bool {
	left := v.budget
	for j := 0; j < v.count; j++ {
		must := quota - total + u.sum(v.ball[j])
		if must > 0 {
			left -= min(must, int(v.shortage[j]))
			if left < 0 {
				return false
			}
		}
	}
	return left >= 0
}
func (v *cone) maxHere(hi int) int {
	for hi > 0 {
		cost := 0
		for j := 0; j < v.count; j++ {
			cost += min(hi, int(v.shortage[j]))
		}
		if cost <= v.budget {
			break
		}
		hi--
	}
	return hi
}

// Given bounds on all vertices, tighten the coordinate bounds at
// each distance in one pass. For balls not containing a vertex, the
// previous mandatory count remains a valid (possibly loose) bound.
func (v *cone) revise(u *caps, total, quota int) (int, bool) {
	var lower [maxRed]int
	slack := v.budget
	for j := 0; j < v.count; j++ {
		lower[j] = min(int(v.shortage[j]), max(0, quota-total+u.sum(v.ball[j])))
		slack -= lower[j]
	}
	if slack < 0 {
		return total, false
	}
	var previous uint32
	for j := 0; j < v.count; j++ {
		if slack >= int(v.shortage[j])-lower[j] {
			break
		}
		for z := v.ball[j] &^ previous; z != 0; {
			i := pop(&z)
			old := u.sum(1 << i)
			limit := min(old, slack+lower[j])
			for limit > 0 {
				need := 0
				for t := j; t < v.count; t++ {
					need += max(0, min(int(v.shortage[t]), limit)-lower[t])
				}
				if need <= slack {
					break
				}
				limit--
			}
			if limit < old {
				u.set(i, limit)
				total -= old - limit
				if total < quota {
					return total, false
				}
			}
		}
		previous = v.ball[j]
	}
	return total, true
}

// Replacing a degree-two blue with leaves on both sides, and exchanging
// colours at a pendant red, are valid for a minimal number of blue roots.
// The reductions apply only when the entire graph is being enumerated.
func (g *graph) limits(r, n, quota int, reduced bool, cones *[bound]cone) (caps, int, bool) {
	var u caps
	total := 0
	for i := range n {
		c := g.cone(1<<i, r)
		if c.budget < 0 {
			return u, 0, false
		}
		cones[i] = c
		hi := r - 1
		if reduced {
			d := bits.OnesCount32(g[i])
			if i >= r && d == 2 || i < r && d == 1 && g[i]&prefix(r) == 0 {
				hi = 0
			}
		}
		z := c.maxHere(hi)
		total += z
		u.set(i, z)
	}
	if total < quota {
		return u, total, false
	}
	for {
		old := total
		for i := range n {
			var ok bool
			total, ok = cones[i].revise(&u, total, quota)
			if !ok {
				return u, total, false
			}
		}
		if old == total {
			return u, total, true
		}
	}
}

// The fixed points of the interval filter can still be optimistic.
// Split one coordinate into disjoint exact assignments. A lower bound
// matters during the search even if some of the caps can still decrease.
func (v *cone) feasible(u, x *caps, total, quota int) bool {
	sum := v.budget
	for j := 0; j < v.count; j++ {
		s := v.ball[j]
		y := max(quota-total+u.sum(s), x.sum(s))
		sum -= min(y, int(v.shortage[j]))
		if sum < 0 {
			return false
		}
	}
	return true
}
