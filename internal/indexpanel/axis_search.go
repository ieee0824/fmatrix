//go:build !armprobe || axisprobe

package indexpanel

import "math/bits"

// The transposed bit stream is used only during setup. Store occurrences
// of the less frequent bit. Across all k columns this costs at most
// 4*k*ceil(m/32) bytes. The histogram is shared between columns/shapes.
type axisBuilder struct {
	m, k, pitch, price int
	ones               [128]int
	rare               []uint32
	count              []uint16
}

func axisInput(x []int8, m, k, price int) (*axisBuilder, int, error) {
	h := (m + 31) / 32
	s := &axisBuilder{m: m, k: k, pitch: h, price: price, rare: make([]uint32, k*h)}
	degree := 0
	for t := range m {
		d := 0
		bit := uint32(1) << (t & 31)
		for j, v := range x[t*k : (t+1)*k] {
			if uint8(v) > 1 {
				return nil, 0, ErrShape
			}
			if v != 0 {
				s.rare[j*h+(t>>5)] |= bit
				s.ones[j]++
				d++
			}
		}
		if t == 0 {
			degree = d
		} else if degree != d {
			degree = -1
		}
	}
	for j, w := range s.ones[:k] {
		if 2*w > m {
			v := s.rare[j*h : (j+1)*h]
			for i := range v {
				v[i] = ^v[i]
			}
			v[h-1] &= ^uint32(0) >> (32*h - m)
		}
	}
	return s, degree, nil
}

// Each of n lines has g cells. For y predicted one-lines the number
// of errors is at least |w-gy|. The number of literals (including the
// base) is min(y,1+n-y). It changes by at most one per step, so only
// the two integers bracketing w/g can minimize this lower bound.
func axisBound(w, n, g, c int) int {
	y := w / g
	r := w - y*g
	lo := c*r + min(y, 1+n-y)
	if r == 0 {
		return lo
	}
	return min(lo, c*(g-r)+min(y+1, n-y))
}

type axisFit struct {
	score, errors int
	base, inner   bool
}

// A strict vote saves at least price units, while switching a literal
// costs at most one. On a tie use the base. Its charge is paid once.
func axisVote(count []uint16, g, price int, inverted bool) axisFit {
	var e, u, v int
	for _, z := range count {
		h := int(z)
		if 2*h > g {
			e += g - h
			u++
		} else {
			e += h
			if 2*h < g {
				v++
			}
		}
	}
	if inverted {
		u, v = v, u
	}
	return axisFit{score: e*price + min(u, 1+v), errors: e, base: 1+v < u}
}

// hist counts the same occurrences by quotient and remainder. For
// 0 <= t < 65535, b <= 32767, the upward reciprocal error is below
// t/2^32 < 1/b. Hence no index can cross a quotient boundary.
func (s *axisBuilder) hist(j, a, b int, inv uint32) ([]uint16, []uint16) {
	buf := s.count[:a+b]
	clear(buf)
	hi, lo := buf[:a], buf[a:]
	for h, word := range s.rare[j*s.pitch : (j+1)*s.pitch] {
		for word != 0 {
			t := uint32(32*h + bits.TrailingZeros32(word))
			i := uint32(uint64(t) * uint64(inv) >> 32)
			hi[i]++
			lo[t-i*uint32(b)]++
			word &= word - 1
		}
	}
	return hi, lo
}

// If buf is non-nil, record the deviations from the selected base.
func (s *axisBuilder) fit(j, a, b int, inv uint32, buf []cutMask) axisFit {
	w := s.ones[j]
	invBits := 2*w > s.m
	if 2*min(w, s.m-w) < min(a, b) {
		constant := axisFit{priceOfConstant(w, s.m, s.price), min(w, s.m-w), invBits, false}
		return constant
	}
	hi, lo := s.hist(j, a, b, inv)
	x, y := axisVote(hi, b, s.price, invBits), axisVote(lo, a, s.price, invBits)
	if y.score < x.score || (y.score == x.score && y.errors < x.errors) {
		x = y
		x.inner = true
	}
	if buf != nil {
		ids, offset, g := hi, 0, b
		if x.inner {
			ids, offset, g = lo, a, a
		}
		for i, z := range ids {
			h := int(z)
			if invBits {
				h = g - h
			}
			if 2*h != g && (2*h > g) != x.base {
				buf[offset+i].toggle(j)
			}
		}
	}
	return x
}

func priceOfConstant(w, m, c int) int {
	if 2*w > m {
		return 1 + c*(m-w)
	}
	return c * w
}

type axisChoice struct{ score, errors, q int }

func (x axisChoice) better(y axisChoice) bool {
	return x.score < y.score || x.score == y.score && y.q != 0 &&
		(x.errors < y.errors || x.errors == y.errors && x.q < y.q)
}

func (s *axisBuilder) try(best axisChoice, b int, prune bool) axisChoice {
	a := s.m / b
	z := axisChoice{score: 4 + 9*(a+b), q: b}
	var floors [128]int
	if prune {
		if !z.better(best) {
			return best
		}
		for j, w := range s.ones[:s.k] {
			floors[j] = min(axisBound(w, a, b, s.price), axisBound(w, b, a, s.price))
			z.score += floors[j]
			if !z.better(best) {
				return best
			}
		}
	}
	if s.count == nil {
		s.count = make([]uint16, s.m/2+2)
	}
	inv := ^uint32(0)/uint32(b) + 1
	for j := range s.k {
		col := s.fit(j, a, b, inv, nil)
		z.score += col.score - floors[j]
		z.errors += col.errors
		if prune && !z.better(best) {
			return best
		}
	}
	if z.better(best) {
		return z
	}
	return best
}

// Visit both orientations, close to square first. q=0 represents the
// incumbent fallback, which wins all ties.
func (s *axisBuilder) solve(limit int, prune bool) axisChoice {
	best := axisChoice{score: limit}
	d := 1
	for (d+1)*(d+1) <= s.m {
		d++
	}
	for ; d >= 2; d-- {
		if s.m%d != 0 {
			continue
		}
		e := s.m / d
		if prune && 4+9*(d+e) > best.score {
			break
		}
		best = s.try(best, d, prune)
		if e != d {
			best = s.try(best, e, prune)
		}
	}
	return best
}
