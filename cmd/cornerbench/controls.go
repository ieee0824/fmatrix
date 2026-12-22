package main

import "fmatrix/corner"

// A (L_k F L_n^T). This alternative compresses only B. The scan of
// A runs backwards, so no dense matrix of suffix sums is stored.
func oneRight(c []int64, a []int32, f []corner.Entry, sums []int64, k, n int) {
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

// Opposite direction. BT holds contiguous columns of B. The output
// is scattered into its required row-major order.
func oneLeft(c []int64, e []corner.Entry, bt []int32, work []int64, m, k, n int) {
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

func triple(c []int64, a, b []int32, m, k, n int) {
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

func as64(src []int32) []float64 {
	dst := make([]float64, len(src))
	for i, x := range src {
		dst[i] = float64(x)
	}
	return dst
}

// A group of height h is pretransposed to k by h. Its leading
// dimension is h, which can be smaller in the final group.
func panels(a []int32, m, k, step int) []float64 {
	dst := make([]float64, len(a))
	for i := 0; i < m; i += step {
		h := min(step, m-i)
		for t := 0; t < k; t++ {
			for j := 0; j < h; j++ {
				dst[i*k+t*h+j] = float64(a[(i+j)*k+t])
			}
		}
	}
	return dst
}

// Set by the Accelerate build. step zero uses ordinary row-major A.
var dgemm func(c, a, b []float64, m, k, n, step int) func(int)
