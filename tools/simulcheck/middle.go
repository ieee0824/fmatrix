package main

type middleStep32 struct {
	middleStep
	u, v, negB, negC, scale float32
}
type middleSpan struct {
	first, end, count int
	step              [9]middleStep32
}
type middleCap struct{ col, limit int }
type middlePlan struct {
	nine                   bool
	h, q, width            int
	spans                  []middleSpan
	masks                  *overlapMasks
	pending                []middleCap
	packed, scratch, delta []float32
}
type middleStats struct {
	intersections, mismatch, singles, unresolved, dots int
	fallback                                           bool
}

// All preparation of the right operand is independent of A. Candidates
// for intersections are retained, not evaluated, until the timed call.
func (r *rowData) middlePlan(j int, m *overlapMasks) *middlePlan {
	return r.middleAs(j, m, false, true)
}

func (r *rowData) middleAs(j int, m *overlapMasks, nine, align bool) *middlePlan {
	h, k, n := r.n/3, r.k, r.n
	if r.m < 1 || k < 1 || k > 1152 || n < 1 {
		panic("middle product shape")
	}
	if n%3 != 0 || h < 2 {
		return &middlePlan{}
	}
	g := middleLength(k)
	if nine {
		if k > 512 {
			panic("nine shape")
		}
		g = 9
	}
	q := (h + g - 1) / g
	if a := (q + 15) &^ 15; align && 2*a <= h {
		q = a
	}
	if 2*q > h {
		return &middlePlan{}
	}
	p := &middlePlan{nine: nine, h: h, q: q, width: h + q, masks: m, packed: make([]float32, k*(h+q)), scratch: make([]float32, h+q), delta: make([]float32, q)}
	if !p.prepare(k, r.b[j], m.columns[j], make([]int, h+q)) {
		return &middlePlan{}
	}
	return p
}

// Inputs are row major. A fresh plan has zero-length spans and
// pending lists. The bare-metal test supplies fixed buffers.
func (p *middlePlan) prepare(k int, srcB []int8, weight, mass []int) bool {
	h, q, n := p.h, p.q, 3*p.h
	clear(mass)
	for first := 0; first < q; {
		end := q
		if first < h%q {
			end = h % q
		}
		size := 1 + (h-1-first)/q
		var rule middleRule
		if p.nine {
			rule = middleNine()
		} else {
			rule = middleChoice(k, size)
		}
		span := middleSpan{first: first, end: end, count: size}
		bound := 0
		for t, d := range rule[:size] {
			span.step[t] = middleStep32{d, 1 / float32(d.b), 1 / float32(d.b*d.c), -float32(d.b), -float32(d.c), float32(d.beta)}
			_, s := d.bounds()
			bound += s * d.beta
			x, y := d.limits()
			for lane := first; lane < end; lane++ {
				i := lane + t*q
				if weight[i] > x {
					p.pending = append(p.pending, middleCap{i, x})
				}
				if weight[i+h] > y {
					p.pending = append(p.pending, middleCap{i + h, y})
				}
			}
		}
		if bound > 1<<24 {
			return false
		}
		p.spans = append(p.spans, span)
		first = end
	}
	for l := range k {
		src, dst := srcB[l*n:][:n], p.packed[l*p.width:][:p.width]
		for si := range p.spans {
			s := &p.spans[si]
			for lane := s.first; lane < s.end; lane++ {
				check := 0
				for t := range s.count {
					i, d := lane+t*q, &s.step[t]
					x, y, z := int(src[i]), int(src[i+h]), int(src[i+2*h])
					v := x + d.b*(y+d.c*z)
					dst[i] = float32(v)
					mass[i] += oddAbs(v)
					check += d.beta * y
				}
				dst[h+lane] = float32(check)
				mass[h+lane] += oddAbs(check)
			}
		}
	}
	for i, w := range mass {
		if w > 1<<24 || i < h && w > (1<<24)-512 {
			return false
		}
	}
	return true
}

// Certify |X| <= limit. This same test is used only for exceptions
// during recovery. Each side has a separately prepared support mask.
func (p *middlePlan) fits(j, row, col, limit int, s *middleStats) bool {
	if p.masks.bound(j, row, col) <= limit {
		return true
	}
	s.intersections++
	return p.masks.common(j, row, col) <= limit
}

func (p *middlePlan) ready(j int, s *middleStats) bool {
	if p.width == 0 {
		return false
	}
	for _, item := range p.pending {
		for row, w := range p.masks.weight {
			if w > item.limit && !p.fits(j, row, item.col, item.limit, s) {
				return false
			}
		}
	}
	return true
}

// The check is exact. If the changed triple itself passes both
// support bounds, the full block now has zero difference and hence
// every digit is correct. No assumptions on how many digits changed.
func (p *middlePlan) correct(j, row, lane int, span *middleSpan, delta int, dst []float32, s *middleStats) bool {
	h := p.h
	for t := range span.count {
		d := &span.step[t]
		a, v, ok := d.guess(delta)
		if !ok {
			continue
		}
		i := lane + t*p.q
		x := int(dst[i]) + d.b*a
		y := int(dst[i+h]) + d.c*v - a
		if !p.fits(j, row, i, d.b*d.p-1-oddAbs(x), s) ||
			!p.fits(j, row, i+h, d.c*d.q-d.p-oddAbs(y), s) {
			continue
		}
		dst[i] = float32(x)
		dst[i+h] = float32(y)
		dst[i+2*h] -= float32(v)
		return true
	}
	return false
}

func (p *middlePlan) repair(j, row int, raw, dst []float32, smart bool, s *middleStats) {
	for si := range p.spans {
		span := &p.spans[si]
		for lane := span.first; lane < span.end; lane++ {
			v := p.delta[lane]
			if v == 0 {
				continue
			}
			s.mismatch++
			if smart && p.correct(j, row, lane, span, int(v), dst, s) {
				s.singles++
				continue
			}
			h := p.h
			s.unresolved++
			for t := range span.count {
				d, i := &span.step[t], lane+t*p.q
				x, y := p.masks.direct(j, row, i), p.masks.direct(j, row, i+h)
				z := ((int(raw[i])-x)/d.b - y) / d.c
				dst[i], dst[i+h], dst[i+2*h] = float32(x), float32(y), float32(z)
				s.dots += 2
			}
		}
	}
}

func middleScalar(p *middlePlan, span *middleSpan, dst, src []float32, lane int) bool {
	h := p.h
	delta := int(src[h+lane])
	for t := range span.count {
		i, d := lane+t*p.q, &span.step[t]
		z := int(src[i])
		r := centeredOdd(z, d.b)
		a := (z - r) / d.b
		s := centeredOdd(a, d.c)
		dst[i], dst[i+h], dst[i+2*h] = float32(r), float32(s), float32((a-s)/d.c)
		delta -= d.beta * s
	}
	p.delta[lane] = float32(delta)
	return delta != 0
}
