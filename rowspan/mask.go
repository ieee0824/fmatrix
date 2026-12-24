package rowspan

import "math/bits"

// SelectMask is equivalent to SelectTwo on the set bits. Bit i%32 of
// mask[i/32] is slot i. Unused bits in the last word must be zero. The
// scan uses the eight slots on each side of a cut to reject endpoints.
func SelectMask(width, alignment int, mask []uint32, objective Objective) (Double, error) {
	var s TwoScan
	if s.Start(width, alignment, objective) != nil || len(mask) != (width+31)/32 ||
		width&31 != 0 && mask[len(mask)-1]>>uint(width&31) != 0 {
		return Double{}, ErrInput
	}
	return s.one.solveMask(&s, width, alignment, mask, objective), nil
}

// SelectOneMask uses the same endpoint filters as SelectMask while
// solving the one-range problem. It does not allocate the second frontier.
func SelectOneMask(width, alignment int, mask []uint32, objective Objective) (Choice, error) {
	var a Scan
	if a.Start(width, alignment, objective) != nil || len(mask) != (width+31)/32 ||
		width&31 != 0 && mask[len(mask)-1]>>uint(width&31) != 0 {
		return Choice{}, ErrInput
	}
	v := a.solveMask(nil, width, alignment, mask, objective)
	return v.oneChoice(), nil
}

func (v Double) oneChoice() Choice {
	return Choice{v.Start, v.Length, v.Exceptions, v.Payload, v.Cost}
}

// Return all 16 bits straddling the cut at x (eight on each side)
// and the 16 bits needed by the next 15 cuts. x is a multiple of 16.
func neighborhood(mask []uint32, x int) uint32 {
	i := x / 32
	if x&16 != 0 {
		w := mask[i] >> 8
		if i+1 < len(mask) {
			w |= mask[i+1] << 24
		}
		return w
	}
	var w uint32
	if i < len(mask) {
		w = mask[i] << 8
	}
	if i > 0 {
		w |= mask[i-1] >> 24
	}
	return w
}

func (a *Scan) solveMask(s *TwoScan, width, step int, mask []uint32, obj Objective) Double {
	first, last, total := width, 0, 0
	for j, w := range mask {
		if w != 0 {
			if total == 0 {
				first = (32*j + bits.TrailingZeros32(w)) &^ (step - 1)
			}
			last = 32*j + bits.Len32(w)
			total += bits.OnesCount32(w)
		}
	}
	if total == 0 {
		return Double{}
	}
	end := (last + step - 1) &^ (step - 1)
	full := (end - first + 7) &^ 7
	best := singleChoice(price(0, 0, total))
	best.consider(window{max(0, end-full), full, total}, window{}, total, obj)

	q, classes := 6, 3
	if obj == Bytes {
		q, classes = 5, 0
	}
	pad := (width + 7) &^ 7
	cell := uint32(1<<step - 1)
	prev, p := 0, 0
	// Each examined boundary has eight bits of history and lookahead.
	// The last boundary can lie just past the last word.
	for base := max(0, (first-7)&^15); base <= pad && base < end+8; base += 16 {
		w := neighborhood(mask, base)
		limit := min(base+16, pad+step, end+8)
		for x := base; x < limit; x += step {
			before := w & 255
			after := (w >> 8) & 255
			if s != nil && after&cell != 0 {
				// Consecutive nonempty aligned cells need no split.
				// For a genuine gap compare the shortest cover of
				// the occupied prefix and suffix (including padding).
				if prev != 0 && prev < x {
					left := (prev - first + 7) &^ 7
					right := (end - x + 7) &^ 7
					if left+right < full {
						best.consider(window{max(0, prev-left), left, p}, window{end - right, right, total - p}, total, obj)
					}
				}
				prev = x + step
			}
			// The last cell of a mixed interval cannot be empty:
			// shifting left then improves coverage or the tie,
			// except when the range starts at zero.
			prior := before >> uint(8-step)
			if x >= 8 && (prior != 0 || x&7 == 0) && after != 255 && bits.OnesCount8(uint8(before)) >= q {
				a.maskEnd(s, x, p, classes)
			}
			// A full cell immediately before a mixed range also
			// permits that left shift. Close before opening at x.
			if x+8 <= pad && prior != cell && bits.OnesCount8(uint8(after)) >= q {
				a.maskStart(s, x, p, classes)
			}
			p += bits.OnesCount8(uint8(after & cell))
			w >>= uint(step)
		}
	}
	for i := 0; i <= classes; i++ {
		v := a.best[i]
		if v.length != 0 {
			best.consider(v, window{}, total, obj)
		}
		if s == nil {
			continue
		}
		r := s.closed[i]
		if r.length != 0 {
			if candidate := r.score(total); s.prefer(candidate, best) {
				best = candidate
			}
		}
	}
	return best
}

// Cost differences only need exact loop remainders in a class.
// With bytes first a tie in 16*d+4*e implies that e is a multiple
// of four anyway. In that case classMask is zero, combining all four.
func (a *Scan) maskStart(s *TwoScan, x, p, classMask int) {
	q, g := x&7, x/8
	t := p & classMask
	old := &a.marks[q][t]
	d, e := (old.start-x)/8, p-old.before
	if a.seen[q]&(1<<t) == 0 || a.better(16*d+4*e, 54*d+38*(e/4), d) {
		a.seen[q] |= 1 << t
		*old = mark{x, p}
	}
	if s == nil {
		return
	}
	for i := 0; i <= classMask; i++ {
		v := a.best[i]
		if v.length != 0 {
			u := p - v.covered
			s.offer(&s.open[q][u&classMask], twoPath{v.start, v.length, x, v.length/8 - g, u})
		}
	}
}

func (a *Scan) maskEnd(s *TwoScan, x, p, classMask int) {
	q, g := x&7, x/8
	seen := a.seen[q]
	for i := 0; i <= classMask; i++ {
		if seen&(1<<i) != 0 {
			m := a.marks[q][i]
			n, c := x-m.start, p-m.before
			b := &a.best[c&classMask]
			d, e := (n-b.length)/8, b.covered-c
			tie := d
			if tie == 0 {
				tie = m.start - b.start
			}
			if b.length == 0 || a.better(16*d+4*e, 54*d+38*(e/4), tie) {
				*b = window{m.start, n, c}
			}
		}
		if s == nil {
			continue
		}
		v := s.open[q][i]
		if v.length != 0 {
			v.blocks += g
			v.outside -= p
			s.offer(&s.closed[v.outside&classMask], v)
		}
	}
}
