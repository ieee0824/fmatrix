// Package intproduct holds the exact controls shared by the host and
// the ARMv6 benchmark. No timers, I/O or allocations are needed here.
package intproduct

import "fmatrix/corner"

// OneRight evaluates A (L_k F L_n^T). This alternative compresses only B. The scan of
// A runs backwards, so no dense matrix of suffix sums is stored.
func OneRight(c []int64, a []int32, f []corner.Entry, sums []int64, k, n int) {
	for i := 0; i < len(c); i += n {
		v := a[:k]
		a = a[k:]
		var h int64
		for t := k - 1; t >= 0; t-- {
			h += int64(v[t])
			sums[t] = h
		}
		row := c[i : i+n]
		clear(row)
		for _, x := range f {
			row[x.Col] += sums[x.Row] * x.Value
		}
		for j := 1; j < n; j++ {
			row[j] += row[j-1]
		}
	}
}

// OneLeft takes the opposite direction. BT holds contiguous columns of B. The output
// is scattered into its required row-major order.
func OneLeft(c []int64, e []corner.Entry, bt []int32, work []int64, m, k, n int) {
	sums, points := work[:k], work[k:k+m]
	for j := range n {
		col := bt[j*k : j*k+k]
		var h int64
		for t := k - 1; t >= 0; t-- {
			h += int64(col[t])
			sums[t] = h
		}
		clear(points)
		for _, x := range e {
			points[x.Row] += sums[x.Col] * x.Value
		}
		var total int64
		for i, v := range points {
			total += v
			c[i*n+j] = total
		}
	}
}

// Triple evaluates the standard i,k,j loop with int64 accumulators.
func Triple(c []int64, a, b []int32, m, k, n int) {
	for i := range m {
		row := c[i*n : i*n+n]
		clear(row)
		for u, x := range a[i*k : i*k+k] {
			for j, y := range b[u*n : u*n+n] {
				row[j] += int64(x) * int64(y)
			}
		}
	}
}

// Gaps is the unit-coefficient control for cumulative histograms.
func Gaps(c []int64, before, after []int32, k int) {
	n := len(after)
	if len(c) != len(before)*n {
		panic("invalid output shape")
	}
	for i, x := range before {
		var acc int64
		out := c[i*n : i*n+n]
		for j, y := range after {
			acc += int64(k) - int64(max(x, y))
			out[j] = acc
			if i != 0 {
				out[j] += c[(i-1)*n+j]
			}
		}
	}
}

// GapRows uses pre-existing intervals directly and moves the previous
// row test outside the inner loop. Intervals have already been clipped
// to [0,k]. This is the same recurrence as Gaps with no transform.
func GapRows(c []int64, before, after []int32, k int) {
	n := len(after)
	if len(c) != len(before)*n || k < 0 || int32(k) < 0 || int(int32(k)) != k {
		panic("invalid gap shape")
	}
	var prev []int64
	for _, x := range before {
		var acc int64
		row := c[:n:n]
		if prev == nil {
			for j, y := range after {
				acc += int64(int32(k) - max(x, y))
				row[j] = acc
			}
		} else {
			for j, y := range after {
				acc += int64(int32(k) - max(x, y))
				row[j] = prev[j] + acc
			}
		}
		prev, c = row, c[n:]
	}
}
