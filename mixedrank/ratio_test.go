package mixedrank

import (
	"math"
	"testing"
)

// Generate the factors of the two large examples. The tests never
// need to allocate the full b^4 matrix to check the separate ranks.
func TestDirectionRatio(t *testing.T) {
	for _, tc := range []struct {
		b, k, limit int
		h           [][]int64
		q, g        int
		maxRow      int64
	}{
		{79, 16, 4, [][]int64{{11, 26, 54, 34, 24}, {13, 50, 46, 60, 42}, {9, 28, 58, 4, 38}, {49, 44, 2, 54, 14}, {23, 56, 50, 12, 22}}, 685, 513, 26302623503897655},
		{120, 15, 5, [][]int64{{15, 46, 4}, {37, 32, 52}, {37, 14, 38}}, 669, 501, 36505443176243565},
	} {
		b, k, h := tc.b, tc.k, tc.h
		r := len(h)
		v := make([][]int, r)
		for j := range r {
			v[j] = make([]int, k)
			v[j][j] = 1
		}
		at := r
		for x := 1; x <= tc.limit; x++ {
			for y := 1; y <= tc.limit; y++ {
				u, z := x, y
				for z != 0 {
					u, z = z, u%z
				}
				if u != 1 || at == k {
					continue
				}
				for i := range r {
					w := 2
					for j := range r - 1 {
						if j < i {
							w *= x
						} else {
							w *= y
						}
					}
					v[i][at] = w
				}
				at++
			}
		}
		if at != k {
			t.Fatal("directions")
		}
		checks := 0
		var selectCols func([]int, int)
		selectCols = func(cols []int, start int) {
			if len(cols) < r {
				for j := start; j <= k-r+len(cols); j++ {
					selectCols(append(cols, j), j+1)
				}
				return
			}
			m := make([][]int, r)
			for i := range r {
				m[i] = make([]int, r)
				for j, c := range cols {
					m[i][j] = v[i][c]
				}
			}
			if rankOf(m) != r {
				t.Fatal("singular subset", cols)
			}
			checks++
		}
		selectCols(nil, 0)
		w := make([][]int64, r)
		ws := make([]int64, r)
		for i := range w {
			w[i] = make([]int64, b)
			seen := make(map[int64]bool)
			for col := range b {
				var z int64
				for j := range r {
					z += h[i][j] * int64(v[j][col%k])
				}
				if col >= k {
					z *= int64(2 * (col / k))
				}
				if z <= 0 || z%Prime == 0 || (z%2 != 0) != (col == 0) || seen[z] {
					t.Fatal("W", i, col, z)
				}
				seen[z] = true
				w[i][col] = z
				ws[i] += z
			}
		}
		var primes []int64
	scan:
		for p := int64(3); len(primes) < b+b*b; p += 2 {
			if p == Prime {
				continue
			}
			for j := int64(3); j*j <= p; j += 2 {
				if p%j == 0 {
					continue scan
				}
			}
			for _, seq := range w {
				for _, z := range seq {
					if z%p == 0 {
						continue scan
					}
				}
			}
			primes = append(primes, p)
		}
		d := primes[b:]
		var maxRow int64
		for p := range b {
			var s int64
			for col := range b {
				if col != p {
					d[p*b+col] *= 2
				}
				s += d[p*b+col]
			}
			maxRow = max(maxRow, primes[b-1]*s*ws[p%r])
		}
		if maxRow != tc.maxRow || maxRow > math.MaxInt64/128 {
			t.Fatal("row bound", b, maxRow)
		}
		full := func(n int, entry func(i, j int) int64) {
			m := make([][]int, n)
			for i := range n {
				m[i] = make([]int, n)
				for j := range n {
					m[i][j] = int(entry(i, j) % Prime)
				}
			}
			if rankOf(m) != n {
				t.Fatal("rank", b, n)
			}
		}
		full(r, func(i, j int) int64 { return h[i][j] })
		full(b, func(i, j int) int64 { return d[i*b+j] })
		for _, seq := range w {
			full(b, func(i, j int) int64 { return seq[(b+j-i)%b] })
		}
		for shift := range b {
			full(b, func(p, z int) int64 { return d[p*b+z] * w[p%r][(b+shift-z)%b] })
		}

		// The (0,0) row bundle uses all b positions in physical order.
		// Others have an invertible diagonal rescaling and a cyclic shift.
		local := make([]int64, b*b)
		flags := make([]bool, b)
		for i := range b {
			flags[i] = true
			for j := range b {
				local[i*b+j] = primes[i] * d[i*b] * w[i%r][j]
			}
		}
		shape := Shape{b, b, b, 1}
		a, s, err := CompileLifted(local, shape, Split{ByRow: flags})
		if err != nil || s.Fallbacks != 0 || s.Rank != r || a.Sparse().Multiplies() != tc.q || a.Grouped().Multiplies() != tc.g || 3*tc.q <= 4*tc.g {
			t.Fatal("ratio", b, s, err)
		}
		checkGrouped(t, local, shape, flags)
		t.Log("b", b, "classes", k, "checked bases", checks, "Q", tc.q, "grouped", tc.g, "max row sum", maxRow)
	}
}
