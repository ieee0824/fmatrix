package orbit

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// Compare the capped sweep and its running pair sum against a direct
// sort with physical copies expanded. Exercise repeated maxima and
// ties between the constant and moving distance profiles.
func TestSizeCappedSweep(t *testing.T) {
	r := rand.New(rand.NewPCG(83466, 731))
	for trial := range 256 {
		n, u := 1+r.IntN(30), 3+r.IntN(15)
		type point struct{ low, start, count int }
		sources := make([]point, u)
		w := newRadiusSweep(u, n)
		m := 0
		var row sizeRow
		for j := range sources {
			start := r.IntN(n + 1)
			if j == 0 {
				start = 0
			}
			v := point{r.IntN(start + 1), start, 1 + r.IntN(4)}
			sources[j] = v
			m += v.count
			row.lo.add(v.low, j, v.count)
			row.hi.add(v.start, j, v.count)
			w.add(j, v.low, v.start, v.count)
		}
		row.mult, row.initial = sources[0].count, w.sum
		row.start = r.IntN(n + 1)
		row.low = r.IntN(row.start + 1)
		local := make([]int64, n)
		totals := make([]sizeTotals, n)
		w.accumulate(row.low, row.start, row.mult, local, make([]int, n))
		row.addCapped(w, m, true, local, totals)
		dist := make([]int, 0, m)
		for k, got := range totals {
			dist = dist[:0]
			sum, f := 0, max(row.low, row.start-k)
			for _, v := range sources {
				for range v.count {
					x := max(v.low, v.start-k)
					dist = append(dist, x)
					sum += x
				}
			}
			slices.Sort(dist)
			best, cost := int64(2*f)*radiusUnit, 2*f
			for j, x := range dist[:m-2] {
				cost += x
				best = min(best, int64(cost)*radiusUnit/int64(j+1))
			}
			a, b := sizeLargestTwo(row.lo, row.hi, k)
			if a != dist[m-1] || b != dist[m-2] ||
				got.dist != int64(sum*row.mult) || got.radius != best*int64(row.mult) ||
				got.correction != int64((m-2)*f-sum) {
				t.Fatal(trial, k, dist, row, got, best)
			}
		}
	}
}

// D itself exceeds signed int32. Only two row types are involved.
func TestSizeWidePairSum(t *testing.T) {
	const m, n = 100000, 2
	a := make([]int64, m*n)
	rows := make([]int, m)
	for i := range rows {
		rows[i] = i
		a[i*n+i/(m/2)] = 1
	}
	w, err := prepare(a, m, n, nil, 0, Options{Search: Exact})
	if err != nil {
		t.Fatal(err)
	}
	s := sizeMatrix{w, rows}
	plain := []int{m, m + m/2}
	drop, _ := s.rowBounds(plain)
	for k, v := range drop {
		d := int64(2 - k)
		num := int64(plain[k]) + d*(m/2)*(m/2) + (m - 2) - d*(m/2)
		want := int((num + (m - 2)) / (m - 1))
		if v != want {
			t.Fatal(k, v, want)
		}
	}
}
