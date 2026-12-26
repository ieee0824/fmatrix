package roworder

import "slices"

// An absent directed arc denotes a restart. A small dense lookup table is
// used only when it is within a constant factor of the sparse input.
type gains struct {
	n      int
	dense  []uint16
	sparse map[uint32]uint16
}

func (m *model) lookup() gains {
	n := len(m.degree)
	w := gains{n: n}
	if n <= 2048 && int64(n)*int64(n) <= 8*int64(len(m.arcs)) {
		w.dense = make([]uint16, n*n)
		for _, a := range m.arcs {
			w.dense[a.from*n+a.to] = uint16(a.gain)
		}
	} else {
		w.sparse = make(map[uint32]uint16, len(m.arcs))
		for _, a := range m.arcs {
			w.sparse[uint32(a.from)<<16|uint32(a.to)] = uint16(a.gain)
		}
	}
	return w
}

func (w *gains) at(a, b int) int {
	if a < 0 || b < 0 {
		return 0
	}
	if w.dense != nil {
		return int(w.dense[a*w.n+b])
	}
	return int(w.sparse[uint32(a)<<16|uint32(b)])
}

// Positions are 1-based. A reversal has after=-1. A move cuts [l,r] and
// splices it after the old position 'after' (zero is the front sentinel).
type move struct {
	l, r, after int
	gain        int64
}

func (s move) apply(v []int) {
	if s.after == -1 {
		slices.Reverse(v[s.l : s.r+1])
		return
	}
	l, m, r := s.l, s.r+1, s.after+1
	if s.after < s.l {
		l, m, r = s.after+1, s.l, s.r+1
	}
	slices.Reverse(v[l:m])
	slices.Reverse(v[m:r])
	slices.Reverse(v[l:r])
}

type search struct {
	gains
	v, pos, in []int
	reverse    []int64
	best       move
}

func (s *search) flip(l, r int) {
	b := s.v
	g := int64(s.at(b[l-1], b[r])+s.at(b[l], b[r+1])-s.in[l]-s.in[r+1]) + s.reverse[r] - s.reverse[l]
	if g > s.best.gain {
		s.best = move{l, r, -1, g}
	}
}

func (s *search) splice(l, r, a, gain int, first bool) {
	if l < 1 || r > s.n || l-1 <= a && a <= r {
		return
	}
	b := s.v
	d := gain - s.in[l] - s.in[r+1] - s.in[a+1] + s.at(b[l-1], b[r+1])
	if first {
		d += s.at(b[r], b[a+1])
	} else {
		d += s.at(b[a], b[l])
	}
	if int64(d) > s.best.gain {
		s.best = move{l, r, a, int64(d)}
	}
}

func (s *search) step(arcs []link) move {
	s.best = move{}
	for i := 1; i <= s.n; i++ {
		u, v := s.v[i-1], s.v[i]
		s.pos[v] = i
		s.in[i] = s.at(u, v)
		s.reverse[i] = s.reverse[i-1] + int64(s.at(v, u)-s.in[i])
	}
	for _, a := range arcs {
		i, j := s.pos[a.from], s.pos[a.to]
		if j == i+1 {
			continue
		}
		if i+1 < j {
			s.flip(i+1, j)
			s.flip(i, j-1)
		}
		for width := 1; width <= 3; width++ {
			s.splice(j, j+width-1, i, a.gain, true)
			s.splice(i-width+1, i, j-1, a.gain, false)
		}
	}
	return s.best
}

// Try to introduce each profitable arc by a reversal or by moving a run
// of up to three rows. Changes to the interior of a reversed run are
// accounted for by a signed prefix sum, including independent restarts.
func (m *model) refine(initial Plan, lower int64, limit int) ([]int, int64) {
	n := len(initial.Visits)
	s := search{gains: m.lookup(), v: make([]int, n+2), pos: make([]int, n), in: make([]int, n+2), reverse: make([]int64, n+2)}
	s.v[0], s.v[n+1] = -1, -1
	cost := m.total
	for i, v := range initial.Visits {
		s.v[i+1] = v.Row
		cost -= int64(s.at(s.v[i], v.Row))
	}
	for round := 0; round < limit && cost > lower; round++ {
		best := s.step(m.arcs)
		if best.gain == 0 {
			break
		}
		best.apply(s.v)
		cost -= best.gain
	}
	return s.v[1 : n+1], cost
}
