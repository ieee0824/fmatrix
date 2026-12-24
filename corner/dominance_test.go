package corner

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestWindowDominance(t *testing.T) {
	rng := rand.New(rand.NewPCG(1694, 13372))
	for trial := range 400 {
		axis := 1 + rng.IntN(24)
		pick := func() int32 { return int32(rng.IntN(axis)) }
		// Exercise strict comparisons with many ties, independently
		// of which tuples occur in ordered intervals.
		tail := func() []boundary {
			out := make([]boundary, 5)
			for i := range out {
				out[i] = boundary{pick(), pick()}
			}
			return out
		}
		m, n := 1+rng.IntN(120), 1+rng.IntN(127)
		x, y := make([]int, m), make([]int, n)
		d := dominance{make([]windowQuery, m), make([]windowPoint, n), make(latestTree, n)}
		for i := range x {
			x[i] = i
			a, b := rng.IntN(n+1), rng.IntN(n+1)
			d.q[i] = windowQuery{tail(), pick(), min(a, b), max(a, b), 1 + rng.IntN(100000)}
		}
		for j := range y {
			y[j] = j
			d.p[j] = windowPoint{tail(), pick() - 1, 1 + rng.IntN(100000)}
		}
		for k := range 9 {
			got := d.count(x, y, k)
			var want uint64
			for _, q := range d.q {
				for _, p := range d.p[q.lo:q.hi] {
					if p.previous >= q.threshold {
						continue
					}
					ok := true
					for i := 1; i <= k; i++ {
						if i&1 != 0 {
							ok = ok && q.tail[(i+1)/2].start < p.tail[i/2].end
						} else {
							ok = ok && p.tail[i/2].start < q.tail[i/2].end
						}
					}
					if ok {
						want += uint64(q.copies) * uint64(p.copies)
					}
				}
			}
			if got != want || !slices.Equal(d.tree, make(latestTree, n)) {
				t.Fatal(trial, k, got, want, d.tree)
			}
		}
	}
	if addPairs(math.MaxUint64-6, 2, 4) != math.MaxUint64 || combinePairs(2, math.MaxUint64-1) != math.MaxUint64 {
		t.Fatal("saturation")
	}
}
