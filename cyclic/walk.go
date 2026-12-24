package cyclic

// A cursor returns how many successive samples belong to one source
// run. skip is the distance of the next sample from that run's leading
// edge in the direction of traversal. A large step can skip whole runs.
type cursor struct {
	v             []Run
	i             int
	m, step, skip uint32
	last          int32
	backward      bool
}

func startRun(v []Run, m uint32, last int32, at, step uint32, backward bool) cursor {
	i := findRun(v, at)
	lo, hi := interval(v, i, m)
	skip := at - lo
	if backward {
		skip = hi - 1 - at
	}
	return cursor{v, i, m, step, skip, last, backward}
}

func (s *cursor) next() (uint32, int32) {
	for {
		i := s.i
		lo, hi := interval(s.v, i, s.m)
		if s.backward {
			s.i--
			if s.i < 0 {
				s.i = len(s.v)
			}
		} else {
			s.i++
			if s.i > len(s.v) {
				s.i = 0
			}
		}
		width := hi - lo
		if s.skip >= width {
			s.skip -= width
			continue
		}
		value := s.last
		if i < len(s.v) {
			value = s.v[i].Value
		}
		length := width - s.skip
		if s.step == 1 {
			s.skip = 0
			return length, value
		}
		n := 1 + (length-1)/s.step
		s.skip = n*s.step - length
		return n, value
	}
}

// The c-step order consists of g=gcd(c,m) disjoint cycles. Starting
// at 0,...,g-1 covers every left position exactly once. Along one
// cycle the right table moves by a*c (mod m).
func walkCycles(x, y *runSignal, u, v []Run, z runAxes, w stride) int64 {
	g := gcd(w.left, z.d)
	length := z.d / g
	var sum int64
	b := z.b
	for start := range g {
		left := startRun(u, z.d, x.last, start, w.left, false)
		right := startRun(v, z.d, y.last, b, w.right, w.backward)
		pos := uint32(0)
		cx, vx := left.next()
		cy, vy := right.next()
		for {
			stop := min(cx, cy, length)
			sum += int64(stop-pos) * int64(vx) * int64(vy)
			if stop == length {
				break
			}
			pos = stop
			if stop == cx {
				n, val := left.next()
				cx += n
				vx = val
			}
			if stop == cy {
				n, val := right.next()
				cy += n
				vy = val
			}
		}
		b += z.a
		if b >= z.d {
			b -= z.d
		}
	}
	return sum * int64(z.h)
}

func walk(x, y *runSignal, u, v []Run, z runAxes) int64 {
	if z.d == 1 || x.period != y.period {
		return rectangles(x, y, u, v, z, rectangle)
	}
	if z.a == 1 || z.a == z.d-1 {
		return ordered(x, y, u, v, z)
	}
	return walkCycles(x, y, u, v, z, sharedStride(z.d, z.a, len(u)+1, len(v)+1))
}

// MulWalk uses a common traversal for equal periods. It minimizes
// the number of crossed source intervals over constant-step orders.
// The work can still be large when both steps have to be large.
// Unequal periods fall back to counting pairs. No scratch is needed.
func (p RunPlan) MulWalk(dst []int64) error {
	m, _, n := p.Dims()
	if n == 0 || len(dst)/n != m || len(dst)%n != 0 {
		return ErrShape
	}
	for i := range m {
		x := &p.a.items[i]
		u := p.a.cuts[x.lo:x.hi]
		for j := range n {
			y := &p.b.items[j]
			dst[i*n+j] = walk(x, y, u, p.b.cuts[y.lo:y.hi], axes(x, y, p.a.k))
		}
	}
	return nil
}
