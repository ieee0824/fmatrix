package main

import (
	"sort"
	"testing"
)

// Independent constructive upper bound. Only this control uses the
// monotonicity promise. The library's exact search does not see an order,
// any planted coefficients or the number of corruptions.
func basisMonotonePath(a []int64, n, g int, labels []int, e int) int {
	order, sign := make([]int, n), make([]int64, n)
	abs := func(x int64) uint64 {
		if x < 0 {
			return -uint64(x)
		}
		return uint64(x)
	}
	for j := range n {
		order[j] = j
		neg := 0
		for i := 0; i < 2*e+1; i++ {
			if a[i*n+j] < 0 {
				neg++
			}
		}
		sign[j] = 1
		if neg > e {
			sign[j] = -1
		}
	}
	sort.Slice(order, func(u, v int) bool {
		j, k := order[u], order[v]
		count := 0
		for i := 0; i < 4*e+1; i++ {
			if abs(a[i*n+j]) < abs(a[i*n+k]) {
				count++
			}
		}
		return count > 2*e
	})
	groups := make([][]int, g)
	for i, h := range labels {
		groups[h] = append(groups[h], i)
	}
	prev, cur := make([]int64, n), make([]int64, n)
	terms := 0
	for _, j := range order {
		value := func(i int) int64 { return sign[j] * a[i*n+j] }
		for h, rows := range groups {
			u := rows[0]
			cur[u] = value(u)
			if h >= 2 {
				cur[u] += value(groups[h-2][0]) - 2*value(groups[h-1][0])
			}
			for i := 1; i < len(rows); i++ {
				cur[rows[i]] = value(rows[i]) - value(rows[i-1])
			}
		}
		for i, v := range cur {
			if v != prev[i] {
				terms++
			}
		}
		prev, cur = cur, prev
	}
	return 2*terms + n - 1 + n + 2*g - 6
}

func TestBasisMonotonePath(t *testing.T) {
	for _, s := range []struct{ q, clean, changed int }{
		{4, 313, 393}, {8, 1389, 1839}, {12, 3077, 4127}, {16, 5533, 7259},
	} {
		for e := range 2 {
			a, _, labels := basisGrid(s.q, e != 0)
			n, g := s.q*s.q, 4*s.q
			got := basisMonotonePath(a, n, g, labels, e)
			want := s.clean
			if e != 0 {
				want = s.changed
			}
			if got != want {
				t.Fatal(s.q, e, got, want)
			}
			t.Logf("q=%d n=%d changes=%d path with recovery=%d", s.q, n, e, got)
		}
	}
}
