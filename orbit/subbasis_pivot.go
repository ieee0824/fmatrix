package orbit

// Starting from 1 correct modulo 2, six Newton iterations give an
// inverse modulo 2^64. The caller has established that v is odd.
func subbasisInverse(v int64) int64 {
	x := int64(1)
	for range 6 {
		x *= 2 - v*x
	}
	return x
}

// Maintain a right change of coordinates C. For each occupied slot k,
// b[active[k]] * C is the kth unit row. An odd new pivot lets us
// replace one such row by the current row without any division in
// the product circuit. No matrix factorizations over floating point.
func (p *BasisPlan) subbasisRows(leaders []int, b []int64, r int) error {
	change := make([]int64, r*r)
	for j := range r {
		change[j*r+j] = 1
	}
	active := make([]int, r) // insertion times, in logical order
	t := make([]int64, r)
	rank := 0
	for i, physical := range leaders {
		clear(t)
		for k, val := range b[i*r:][:r] {
			if val == 0 {
				continue
			}
			for j, a := range change[k*r:][:r] {
				t[j] += val * a
			}
		}
		odd := -1
		nonzero := false
		for j := rank; j < r; j++ {
			if t[j]&1 != 0 {
				odd = j
				break
			}
			if t[j] != 0 {
				nonzero = true
			}
		}
		pivot := -1
		switch {
		case odd >= 0:
			// An independent row modulo 2. Move its odd coordinate
			// to the first free slot. The input row is retained.
			pivot = rank
			if odd != pivot {
				for k := range r {
					row := change[k*r:][:r]
					row[odd], row[pivot] = row[pivot], row[odd]
				}
				t[odd], t[pivot] = t[pivot], t[odd]
			}
			rank++
		case nonzero:
			// Dependent modulo 2, but not spanned modulo 2^64.
			return ErrSubbasis
		default:
			// Exact dependency: t[:rank] are the unique coefficients.
			// Evict the oldest row used, not just the oldest odd one.
			for j, c := range t[:rank] {
				if c == 0 {
					continue
				}
				if pivot < 0 || active[j] < active[pivot] {
					pivot = j
				}
				p.subbasisTerm(leaders[active[j]], c)
			}
			if pivot >= 0 && t[pivot]&1 == 0 {
				return ErrSubbasis
			}
		}
		p.subbasisEnd(physical)
		if pivot < 0 {
			continue
		} // the zero row contributes no relation
		active[pivot] = i
		inv := subbasisInverse(t[pivot])
		for k := range r {
			row := change[k*r:][:r]
			u := row[pivot] * inv
			for j, c := range t {
				row[j] -= u * c
			}
			row[pivot] = u
		}
	}
	p.stat.Rank = rank
	return nil
}
