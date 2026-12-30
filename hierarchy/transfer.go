package hierarchy

import (
	"math"
	"math/bits"
	"slices"
)

// Products of two original entries need up to 126 bits. Never round
// their ratio or compare just the low word.
func compare(x, y ratio) int {
	ah, al := bits.Mul64(uint64(x.num), uint64(y.den))
	bh, bl := bits.Mul64(uint64(y.num), uint64(x.den))
	if ah < bh || ah == bh && al < bl {
		return -1
	}
	if ah == bh && al == bl {
		return 0
	}
	return 1
}
func times(x, y int64) int64 {
	if x > 0 && y > 0 && x <= math.MaxInt64/y {
		return x * y
	}
	return 0
}
func lcm(x, y int64) int64 { return times(x/gcd(x, y), y) }

// Recover a primitive v from M_ij = d_i(v_j+S_ij), with positive
// integers d_i,v_j and nonnegative S. Fewer than half of each column
// may be corrected. Ratios below v_j/v_0 then need a correction in
// column 0, and ratios above it need one in column j.
func primitive(M []int64, m int) []int64 {
	v := make([]int64, m)
	ratios, mid := make([]ratio, m), make([]ratio, m)
	common := int64(1)
	for j := range m {
		for i := range m {
			ratios[i] = ratio{M[i*m+j], M[i*m]}
		}
		slices.SortFunc(ratios, compare)
		r := ratios[m/2]
		mid[j] = frac(r.num, r.den)
		common = lcm(common, mid[j].den)
		if common == 0 {
			return nil
		}
	}
	for j, x := range mid {
		v[j] = times(common/x.den, x.num)
		if v[j] == 0 {
			return nil
		}
	}
	return v
}

// fit replaces M by the recovered integer transfer. Each row needs at
// least one unmodified entry. The row minimum gives d_i times the gcd
// of v. Restore just enough of the common multiplier to keep all
// corrections integral.
func fit(M []int64, m int) (transfer, bool) {
	w := primitive(M, m)
	if w == nil {
		return transfer{}, false
	}
	d := make([]int64, m)
	c := int64(1)
	for i := range m {
		d[i] = math.MaxInt64
		row := M[i*m:][:m]
		for j, x := range row {
			d[i] = min(d[i], x/w[j])
		}
		if d[i] == 0 {
			return transfer{}, false
		}
		for _, x := range row {
			c = lcm(c, d[i]/gcd(x, d[i]))
			if c == 0 {
				return transfer{}, false
			}
		}
	}
	h := transfer{v: w, unit: -1}
	for j, x := range w {
		w[j] = times(x, c)
		if w[j] == 0 {
			return transfer{}, false
		}
		if w[j] == 1 {
			h.unit = j
		}
	}
	used := make([]int, m)
	for i, s := range d {
		if s%c != 0 {
			return transfer{}, false
		}
		s /= c
		untouched := false
		for j := range m {
			k := i*m + j
			if M[k]%s != 0 {
				return transfer{}, false
			}
			M[k] /= s
			diff := M[k] - w[j]
			if diff < 0 {
				return transfer{}, false
			}
			if diff == 0 {
				untouched = true
				continue
			}
			used[j]++
			if 2*used[j] >= m {
				return transfer{}, false
			}
			h.corrections = append(h.corrections, correction{i, j, diff})
		}
		if !untouched {
			return transfer{}, false
		}
	}
	return h, true
}

// Use a minimum transfer coefficient to recover one child value.
// Only one exact division per parent rectangle row is needed. If any
// product would exceed MaxInt64 it cannot equal the positive input.
func (v view) restore(row []int64, q, b int, rows, cols []int, weights []int64) bool {
	lo, hi := 0, magnitude(weights[0])
	for j, w := range weights {
		w = magnitude(w)
		if w < magnitude(weights[lo]) {
			lo = j
		}
		hi = max(hi, w)
	}
	limit := int64(math.MaxInt64) / hi
	factor := weights[lo]
	for p, r := range rows {
		first := v.raw(r, cols[lo*b+q])
		scale := first
		if factor != 1 {
			if first%factor != 0 {
				return false
			}
			scale = first / factor
		}
		if magnitude(scale) > limit {
			return false
		}
		row[p*b+q] = scale
		for j, c := range weights {
			if v.raw(r, cols[j*b+q]) != c*scale {
				return false
			}
		}
	}
	return true
}

// Recover one set of children in forward orientation. Run the same
// code on the transpose for the opposite set. Validate all entries,
// including p=0 and the column used to recover the child value.
func (v view) factor(dst *line, b int, rows, cols []int) bool {
	m := b / 2
	M := make([]int64, m*m)
	neg := make([]bool, m*m)
	dst.transforms = make([]transfer, b)
	dst.children = make([]Matrix, m)
	for i := range m {
		dst.children[i].dense = make([]int64, b*b)
	}
	for q := range b {
		signed := false
		for i := range m {
			for j := range m {
				a := v.raw(rows[i*b], cols[j*b+q])
				neg[i*m+j] = a < 0
				signed = signed || a < 0
				M[i*m+j] = magnitude(a)
			}
		}
		h, ok := fit(M, m)
		if !ok || (signed && !h.orient(M, neg)) {
			return false
		}
		dst.transforms[q] = h
		for i := range m {
			weights := M[i*m:][:m]
			if !v.restore(dst.children[i].dense, q, b, rows[i*b:][:b], cols, weights) {
				return false
			}
		}
	}
	return true
}

// validate checks the whole candidate before any child is expanded.
func (v view) validate(z *branches, b int) *branches {
	if z == nil {
		return nil
	}
	for side := range 2 {
		for g := range 2 {
			rows, cols := z.maps(side, g)
			if !v.factor(&z.lines[side][g], b, rows, cols) {
				return nil
			}
		}
		v = v.transpose()
	}
	return z
}

func (o Options) discover(a []int64, n, b, depth int) *branches {
	if !usable(a) {
		return nil
	}
	v := view{a, n, false}
	var z *branches
	if o.Search == Refine {
		z = v.validate(v.refinedIndices(b, o.Seed), b)
	} else if o.Search != Votes {
		all := serial(n)
		x, ok := v.seed(all, all, b/2, true)
		if !ok {
			return nil
		}
		z = v.validate(v.minorIndices(b, all, x), b)
	}
	if z == nil && (o.Search == Auto || o.Search == Votes) {
		z = v.validate(v.indices(b), b)
	}
	if z == nil {
		return nil
	}
	for side := range 2 {
		for g := range 2 {
			children := z.lines[side][g].children
			for i := range children {
				children[i] = o.build(children[i].dense, b, true, depth+1)
			}
		}
	}
	return z
}
