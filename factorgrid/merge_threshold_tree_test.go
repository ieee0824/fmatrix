package factorgrid

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestMergeThresholdTreeGap(t *testing.T) {
	q := newThresholdTree(7, 4)
	q.activate(2, []int{2, 6, 6, 7})
	q.activate(3, []int{7, 7, 7, 7})
	q.setPair(1, 4, 0, []int{4, 4, 6, 7})
	// The larger [1,4] node must not round the first endpoint up to 4.
	want := []int{2, 4, 4, 6}
	for b, got := range q.prefix(2) {
		if got.cut != 2 || got.end != want[b] {
			t.Fatalf("prefix(2), budget %d: %+v", b, got)
		}
	}
	if q.close(2) != 2 || q.close(3) != 4 {
		t.Fatal("a later free cut must not hide an earlier gap")
	}
}

// The oracle pays every occurrence separately and keeps all IDs, even
// those falling outside the first K limits of a node.
func TestMergeThresholdTreeLimits(t *testing.T) {
	rng := rand.New(rand.NewPCG(31217, 364))
	type pair struct {
		lo, hi int
		limit  []int
	}
	for _, d := range []int{1, 2, 5, 8, 13} {
		for _, K := range []int{1, 2, 5} {
			q := newThresholdTree(d, K)
			limits := func(lo int) []int {
				x := make([]int, K)
				for i := range x {
					x[i] = lo + rng.IntN(d-lo+1)
				}
				slices.Sort(x)
				return x
			}
			base := make([][]int, d+1)
			for k := 1; k <= d; k++ {
				base[k] = make([]int, K)
				for i := range base[k] {
					base[k][i] = k
				}
			}
			var pairs []pair
			check := func() {
				t.Helper()
				best := make([]int, K)
				rho := make([][]int, d+1)
				for k := 1; k <= d; k++ {
					rho[k] = make([]int, K)
					for b := range K {
						rho[k][b] = k
					}
					for r := k + 1; r <= d; r++ {
						cost := 0
						pay := func(x []int) {
							for _, end := range x {
								if end < r {
									cost++
								}
							}
						}
						pay(base[k])
						for _, p := range pairs {
							if p.lo <= k && k <= p.hi {
								pay(p.limit)
							}
						}
						for b := cost; b < K; b++ {
							rho[k][b] = r
						}
					}
					for b, x := range q.prefix(k) {
						best[b] = max(best[b], rho[k][b])
						if x.end != best[b] || x.cut < 1 || x.cut > k || rho[x.cut][b] != x.end {
							t.Fatalf("d=%d K=%d prefix(%d)[%d]=%+v want %d", d, K, k, b, x, best[b])
						}
					}
				}
				for start := 1; start <= d; start++ {
					end := start
					for k := 1; k <= end; k++ {
						end = max(end, rho[k][0])
					}
					if got := q.close(start); got != end {
						t.Fatalf("d=%d K=%d close(%d)=%d want %d", d, K, start, got, end)
					}
				}
			}
			check()
			for k := d; k >= 1; k-- {
				x := limits(k)
				base[k] = slices.Clone(x)
				q.activate(k, x)
				clear(x)
				check()
				if k == d {
					continue
				}
				hi := k + rng.IntN(d-k)
				for range 4 {
					pairs = append(pairs, pair{k, hi, limits(d)})
				}
				for range 8 {
					id := rng.IntN(len(pairs))
					p := &pairs[id]
					x = limits(p.hi)
					for b := range K {
						x[b] = min(x[b], p.limit[b])
					}
					p.limit = slices.Clone(x)
					q.setPair(p.lo, p.hi, id, x)
					clear(x)
					check()
				}
			}
		}
	}
}
