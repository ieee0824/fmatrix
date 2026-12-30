package main

import "slices"

// Propose two small integer column dependencies in each group of
// eight. The first six columns and the aligned six rows are a fixed
// prior. The actual coefficients and the valid groups are unknown.
const basis = 6

type proposal [basis][2]int64

type localStats struct {
	hits                int
	ring, verify, shift uint64
}

// Solve the six-row system modulo eight. An odd pivot is its own
// inverse. The price counts additions, subtractions and multiplications
// in this small ring. Assignments, bit masks and tests are not charged.
func guess(a []int64, n, first int, ops *uint64) (proposal, bool) {
	var m [basis][basis + 2]uint64
	for i := range basis {
		for j := range basis + 2 {
			m[i][j] = uint64(a[(first+i)*n+first+j]) & 7
		}
	}
	for k := range basis {
		i := k
		for i < basis && m[i][k]&1 == 0 {
			i++
		}
		if i == basis {
			return proposal{}, false
		}
		m[i], m[k] = m[k], m[i]
		if pivot := m[k][k]; pivot != 1 {
			for j := k + 1; j < basis+2; j++ {
				m[k][j] = pivot * m[k][j] & 7
				*ops += 1
			}
		}
		m[k][k] = 1
		for i := range basis {
			scale := m[i][k]
			if i == k || scale == 0 {
				continue
			}
			for j := k + 1; j < basis+2; j++ {
				v := m[k][j]
				if scale != 1 {
					v *= scale
					*ops += 1
				}
				m[i][j] = (m[i][j] - v) & 7
				*ops += 1
			}
			m[i][k] = 0
		}
	}
	var out proposal
	for i := range basis {
		for j := range 2 {
			out[i][j] = int64(m[i][basis+j])
		}
	}
	return out, true
}

// A three-bit fit never suffices to accept a proposal. Verify every
// coordinate in the ring used by Evaluate. For the command's generated
// data the small nonnegative dot products fit in signed int64 as well.
func verify(a []int64, n, first int, q proposal, c *cost) bool {
	for i := range n {
		row := a[i*n+first:]
		for j := range 2 {
			var v int64
			for k := range basis {
				c.accumulate(&v, q[k][j], row[k])
			}
			if v != row[basis+j] {
				return false
			}
		}
	}
	return true
}

// Replace B rows in the accepted groups only. The original A and B
// stay available for all other alternatives. The tail is untouched.
func local(a, b []int64, n int) ([]int64, localStats) {
	y := slices.Clone(b)
	var stats localStats
	var v, s cost
	for first := 0; first+basis+2 <= n; first += basis + 2 {
		q, ok := guess(a, n, first, &stats.ring)
		if !ok || !verify(a, n, first, q, &v) {
			continue
		}
		stats.hits++
		z := first + basis
		for i := range basis {
			for j := range n {
				for t := range 2 {
					s.accumulate(&y[(first+i)*n+j], q[i][t], b[(z+t)*n+j])
				}
			}
		}
		clear(y[z*n : (z+2)*n])
	}
	stats.verify = v.total()
	stats.shift = s.total()
	return y, stats
}
