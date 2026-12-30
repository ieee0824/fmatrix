package hierarchy

import "math"

// MinInt64 has no positive signed magnitude. Zero would leave some
// ratios undefined. Reject both before taking any absolute value.
func usable(a []int64) bool {
	for _, x := range a {
		if x == 0 || x == math.MinInt64 {
			return false
		}
	}
	return true
}
func magnitude(x int64) int64 {
	if x < 0 {
		return -x
	}
	return x
}
func signedValue(x int64, negative bool) int64 {
	if negative {
		return -x
	}
	return x
}

// The magnitude-only fit has marked every corrected edge. The
// remaining bipartite graph has a common neighbour for every pair
// of columns and at least one neighbour in each row. Hence its edge
// signs factor into row and column signs, up to global inversion,
// or a disagreement proves that this signed split cannot be used.
// A row sign is absorbed into a column of the child. The recovered
// correction itself must fit, even if its two summands have opposite
// signs. No correction is ever accepted on modular equality alone.
func (h *transfer) orient(M []int64, neg []bool) bool {
	m := len(h.v)
	ref := max(h.unit, 0)
	negV := make([]bool, m)
	for j := range m {
		i := 0
		for ; i < m; i++ {
			x, y := i*m+j, i*m+ref
			if M[x] == h.v[j] && M[y] == h.v[ref] {
				negV[j] = neg[x] != neg[y]
				break
			}
		}
		if i == m {
			return false
		}
	}
	c := 0
	for i := range m {
		row := M[i*m:][:m]
		k := 0
		for k < m && row[k] != h.v[k] {
			k++
		}
		if k == m {
			return false
		}
		negD := neg[i*m+k] != negV[k]
		for j, x := range row {
			negH := neg[i*m+j] != negD
			if x == h.v[j] {
				if negH != negV[j] {
					return false
				}
			} else {
				if negH != negV[j] && x > math.MaxInt64-h.v[j] {
					return false
				}
				// fit records the corrections in row-major order.
				h.corrections[c].z = signedValue(x, negH) - signedValue(h.v[j], negV[j])
				c++
			}
			row[j] = signedValue(x, negH)
		}
	}
	for j, x := range h.v {
		h.v[j] = signedValue(x, negV[j])
	}
	return true
}
