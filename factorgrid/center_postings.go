package factorgrid

import "math/bits"

// Coordinates appearing only on one side affect unilateral offsets.
// Their identities are no longer needed if those offsets are retained.
func (c *centerCompiler) project(fn func([]centerLabel, []centerLabel)) {
	shared := centerSupport(c.rows) & centerSupport(c.cols)
	rows, id := centerGroups(c.rows, shared)
	cols, jd := centerGroups(c.cols, shared)
	c.centerSum(cols, c.cols, jd)
	if !c.full {
		fn(rows, cols)
	}
	if !c.full {
		c.centerScatter(c.rows, rows, id)
	}
}

// Sum the inputs with equal physical intersection count before applying
// each row's profile. Costs one visit per projected pair.
func (c *centerCompiler) histogram(rows, cols []centerLabel) {
	if !c.spend(uint64(len(rows)) * uint64(len(cols))) {
		return
	}
	for i, r := range rows {
		if c.full {
			return
		}
		var sums [65]wire
		base := bits.OnesCount64(c.p & c.q)
		for _, s := range cols {
			t := base + r.offset + s.offset + c.shift(r.mask&s.mask)
			sums[t] = c.add(sums[t], s.value)
		}
		for t, x := range sums {
			if x != 0 {
				rows[i].value = c.add(rows[i].value, c.scale(x, c.delta.term(0, 0, t-base)))
			}
		}
	}
}

// Start with every pair at its uncorrected offset, aggregated on both
// sides. A posting list reports pairs with at least one common flip.
// Correct each such pair just once, even if it occurs in many lists.
func (c *centerCompiler) postings(rows, cols []centerLabel) {
	row, id := centerGroups(rows, 0)
	col, jd := centerGroups(cols, 0)
	c.centerSum(col, cols, jd)
	c.closeAll(row, col, 0, 0)
	if c.full {
		return
	}
	c.centerScatter(rows, row, id)
	var post [64][]int
	last := make([]int, len(cols))
	for j, s := range cols {
		if !c.spend(uint64(bits.OnesCount64(s.mask))) {
			return
		}
		for z := s.mask; z != 0; z &= z - 1 {
			k := bits.TrailingZeros64(z)
			post[k] = append(post[k], j)
		}
	}
	for i, r := range rows {
		for z := r.mask; z != 0; z &= z - 1 {
			indices := post[bits.TrailingZeros64(z)]
			if !c.spend(uint64(len(indices))) {
				return
			}
			for _, j := range indices {
				if last[j] == i+1 {
					continue
				}
				last[j] = i + 1
				s := cols[j]
				a, d := r.offset+s.offset, c.shift(r.mask&s.mask)
				if d == 0 {
					continue
				}
				coeff := c.delta.term(0, 0, a+d) - c.delta.term(0, 0, a)
				rows[i].value = c.add(rows[i].value, c.scale(s.value, coeff))
				if c.full {
					return
				}
			}
		}
	}
}
