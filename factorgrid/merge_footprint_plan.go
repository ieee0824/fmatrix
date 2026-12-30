package factorgrid

import "math/bits"

// At one work word per slot the only profitable nonempty change is
// to close an isolated one-term gap in both neighboring runs. It may
// depend on whether a neighboring empty output reads a zero reference.
func footprintPeak(c []int, i int) (free, coupled bool) {
	if i == 0 || i+1 == len(c) || c[i] < 2 {
		return false, false
	}
	k := c[i] - 1
	l, r := c[i-1], c[i+1]
	if l == k && r == k {
		return true, false
	}
	return false, k == 1 && l <= 1 && r <= 1
}

type footprintLayer [2]byteRunMask

type footprintPlan struct {
	b           byteRunModel
	path        []byte
	width, free int
	check, rows []footprintLayer
	front       [3][]footprintLayer
	miss        bool
	optimum     uint64 // index bytes plus work for optional retained gates
}

func (b byteRunModel) footprint(lanes int) ([]byte, int, uint64) {
	n := len(b.cap)
	s := footprintPlan{b: b, path: make([]byte, n), width: 2}
	if b.budget < 0 {
		s.width = 4
	}
	coupled := 0
	if lanes == 1 {
		for i := range b.cap {
			free, linked := footprintPeak(b.cap, i)
			if free {
				s.free++
			}
			if linked {
				coupled++
			}
		}
	}
	limit := coupled
	if b.budget >= 0 {
		s.free = min(s.free, b.budget)
		limit = min(coupled, b.budget-s.free)
	}

	// A free peak has the same saving as any admissible coupled peak.
	// Handle the free ones by an end correction instead of a DP axis.
	size := 1 << ((bits.Len(uint(n-1)) + 1) / 2)
	s.rows = make([]footprintLayer, size)
	s.check = make([]footprintLayer, (n+size-1)/size)
	free := s.simple(0, n, -1, -1, limit > 0, -1)
	states := 0
	if b.budget >= 0 && b.measure(s.path).loss+free > b.budget {
		// Count selected peaks or require enough omissions, whichever
		// needs fewer states. The latter is a lower, not an upper bound.
		s.miss = coupled-limit < limit
		bound := min(limit, coupled-limit)
		states = bound + 1
		for i := range s.front {
			s.front[i] = make([]footprintLayer, states)
		}
		s.sweep(0, 1, n, -1, bound, 0)
		v := s.front[0][bound]
		target, count := s.pick(v[0].union(v[1]))
		s.trace(0, n, -1, -1, bound, target)
		free = count
	}
	for i := 0; free > 0; i++ {
		if ok, _ := footprintPeak(b.cap, i); ok {
			s.path[i] = 1
			free--
		}
	}
	return s.path, states, s.optimum
}

// Costs omit the first run header until pick. One extra reference
// costs 8*w+1 eighths of a byte. Keeping a gate adds 64 more. With
// lanes>=2, keeping any optional gate is dominated and is never tried.
func (s *footprintPlan) price(c, d int) int64 {
	if d == 0 {
		return 0
	}
	price := int64(8*s.width + 1)
	if c != 0 {
		price += 64
	}
	return price
}

func (s *footprintPlan) step(prev footprintLayer, p, c, d int) byteRunMask {
	k := runArity(c, d)
	v := prev[0]
	if p >= 0 && p != k {
		v.g += 64
	}
	u := prev[1]
	if u.mask != 0 {
		if runArity(p, 1) != k {
			u.g += 64
		}
		v = v.union(u)
	}
	v.g += s.price(c, d)
	return v
}

// Two additional free peaks always pay for any bitmap rounding.
// For ties prefer the larger number when tracing a fixed target.
func (s *footprintPlan) pick(v byteRunMask) (int64, int) {
	q := s.free
	delta := int64(8*s.width - 63)
	x := v
	x.g += 64 + delta*int64(q)
	if q > 0 {
		y := x
		y.g -= delta
		x = x.union(y)
	}
	g := s.b.target(x, s.width)
	// Record the size before traceback, independently of the selected
	// path and the eventual storage allocation.
	pad := (-int64(s.b.base+s.b.products) - int64(1-8*s.width)*(g&63)) & 63
	s.optimum = uint64(int64(8*s.width+1)*int64(s.b.base)+65*int64(s.b.products)+g+pad) / 8
	g -= 64
	if !v.has(g - delta*int64(q)) {
		q--
	}
	return g - delta*int64(q), q
}

// Solve a segment without an active count constraint. Forced endpoint
// choices are used by the divide-and-conquer traceback. A negative
// target denotes the whole problem, including bitmap rounding.
func (s *footprintPlan) simple(lo, hi, first, last int, allow bool, target int64) int {
	capacity, size := s.b.cap, len(s.rows)
	s.check[0] = footprintLayer{{mask: 1}}
	block := func(j int) footprintLayer {
		start := lo + j*size
		prev, p := s.check[j], -1
		if start > lo {
			p = capacity[start-1]
		}
		for i := start; i < min(hi, start+size); i++ {
			c := capacity[i]
			var next footprintLayer
			if !(i == lo && first == 1 || i+1 == hi && last == 1) {
				next[0] = s.step(prev, p, c, 0)
			}
			_, linked := footprintPeak(capacity, i)
			if (c == 0 || allow && linked) && !(i == lo && first == 0 || i+1 == hi && last == 0) {
				next[1] = s.step(prev, p, c, 1)
			}
			s.rows[i-start] = next
			prev, p = next, c
		}
		return prev
	}

	end := (hi - lo - 1) / size
	for j := 0; j < end; j++ {
		s.check[j+1] = block(j)
	}
	v := block(end)
	count := 0
	if target < 0 {
		target, count = s.pick(v[0].union(v[1]))
	}
	next := -1
	for j := end; j >= 0; j-- {
		if j != end {
			block(j)
		}
		start := lo + j*size
		for i := min(hi, start+size) - 1; i >= start; i-- {
			found := false
			for d, a := range s.rows[i-start] {
				k, g := runArity(capacity[i], d), target
				if next >= 0 && next != k {
					g -= 64
				}
				if a.has(g) {
					s.path[i] = byte(d)
					target, next, found = g-s.price(capacity[i], d), k, true
					break
				}
			}
			if !found {
				panic("run footprint: missing predecessor")
			}
		}
	}
	if target != 0 {
		panic("run footprint: inconsistent segment")
	}
	return count
}
