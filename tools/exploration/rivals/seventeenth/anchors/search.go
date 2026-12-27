package main

import (
	"fmt"
	"math/bits"
)

// Generate cutting planes only when a complete leaf vector violates
// a distance constraint. Every stored test is a global necessary condition.
// Saturated vertices are processed first at a branch.
type search struct {
	r, n, quota int
	g           *graph
	tests       []cone
	single      [bound]cone
	stats       *counts
	result      caps
}

type counts struct {
	Cores, Headroom, Nodes, Survived, Learned, Heights, Found int64
}

func (s *search) try(u, x caps, active uint32, total, used int) bool {
	s.stats.Nodes++
	for j := range s.tests {
		if !s.tests[j].feasible(&u, &x, total, s.quota) {
			if j > 0 {
				s.tests[j], s.tests[j-1] = s.tests[j-1], s.tests[j]
			}
			return false
		}
	}
	if used == s.quota || total == s.quota {
		if total == s.quota {
			x = u
		}
		s.stats.Survived++
		if s.refute(x) {
			s.stats.Learned++
			return false
		}
		s.result = x
		s.stats.Found++
		return true
	}
	if active == 0 {
		return false
	}
	// A stable order is useful for exact reproduction of the counters.
	i := bits.TrailingZeros32(active)
	high := u.sum(1 << i)
	for j := min(high, s.quota-used); j >= max(0, s.quota-total+high); j-- {
		x.set(i, j)
		u.set(i, j)
		if s.try(u, x, active&^(1<<i), total-high+j, used+j) {
			return true
		}
	}
	return false
}

func (s *search) graphPass(g *graph, n int, r, m int, reduce bool, tally *counts) bool {
	s.r, s.n, s.quota = r, n, m+r-n
	s.g, s.stats = g, tally
	tally.Cores++
	u, total, ok := g.limits(r, n, s.quota, reduce, &s.single)
	if !ok {
		return false
	}
	tally.Headroom++
	s.tests = append(s.tests[:0], s.single[:n]...)
	return s.try(u, caps{}, u[0]|u[1]|u[2]|u[3], total, 0)
}

// Try small unions of distance cones first, then the exact enumeration.
func (s *search) refute(x caps) bool {
	for i := 0; i < s.n; i++ {
		for j := 0; j < i; j++ {
			v := s.g.cone(1<<i|1<<j, s.r)
			if !v.fits(&x, s.quota, s.quota) {
				s.tests = append(s.tests, v)
				return true
			}
		}
	}
	for i := 1; i < 1<<s.r; i++ {
		if bits.OnesCount(uint(i)) < 3 {
			continue
		}
		v := s.g.cone(uint32(i), s.r)
		if !v.fits(&x, s.quota, s.quota) {
			s.tests = append(s.tests, v)
			return true
		}
	}
	return s.exact(x)
}

// A legal potential on red vertices extends pointwise maximally as
// h(v)=min_i(p[i]+dist(i,v)). Any leaf can be one unit higher than its
// parent. All intermediate levels occur on some shortest path, so once
// r distinct core points are above a threshold, lower levels are irrelevant.
func (s *search) exact(x caps) bool {
	var d [maxRed][bound]int
	for i := range s.r {
		a := uint32(1 << i)
		for j := 1; a != prefix(s.n); j++ {
			b := s.g.neighbours(a) &^ a
			for z := b; z != 0; {
				d[i][pop(&z)] = j
			}
			a |= b
		}
	}
	var h [bound]int
	var enumerate func(int) bool
	enumerate = func(t int) bool {
		if t < s.r {
			lo, hi := -d[0][t], d[0][t]
			for j := 1; j < t; j++ {
				lo = max(lo, h[j]-d[j][t])
				hi = min(hi, h[j]+d[j][t])
			}
			for u := lo; u <= hi; u++ {
				h[t] = u
				if enumerate(t + 1) {
					return true
				}
			}
			return false
		}
		s.stats.Heights++
		for j := s.r; j < s.n; j++ {
			value := d[0][j]
			for i := 1; i < s.r; i++ {
				value = min(value, h[i]+d[i][j])
			}
			h[j] = value
		}
		top := 0
		for _, value := range h[:s.n] {
			top = max(top, value)
		}
		var v cone
		v.budget = s.r - 2
		for _, value := range h[:s.r] {
			v.budget -= top - value
		}
		var ball uint32
		for j := 0; bits.OnesCount32(ball) < s.r; j++ {
			q := s.r - bits.OnesCount32(ball)
			prior := ball
			for i, value := range h[:s.n] {
				if top-value == j {
					ball |= 1 << i
				}
			}
			if prior == ball {
				panic("missing height")
			}
			v.ball[j] = ball
			v.shortage[j] = uint8(q)
			v.budget += q
			v.count++
		}
		if v.fits(&x, s.quota, s.quota) {
			return false
		}
		s.tests = append(s.tests, v)
		return true
	}
	return enumerate(1)
}

func (s *search) witness() string {
	out := ""
	for i := range s.n {
		out += fmt.Sprintf("%x.%d-", s.g[i], s.result.sum(1<<i))
	}
	return out[:len(out)-1]
}
