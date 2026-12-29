package blockstar

import (
	"fmatrix/internal/sumcases"
	"math/rand/v2"
	"testing"
)

func TestDenseDistinct(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261229, 9002))
	for _, b := range []int{4, 8, 12, 16, 32} {
		n := b * b
		a := sumcases.Cross(b)
		seen := map[int64]bool{}
		for i, x := range a {
			if x <= 0 || seen[x] || (x&1 == 1) != (i/n == i%n) {
				t.Fatal("family", b, i, x)
			}
			seen[x] = true
		}
		g, err := Decompose(a, n, n, b, b, Extract{Scale: true})
		if err != nil || len(g.Blocks) != n || len(g.Patterns) != b*n {
			t.Fatal(b, len(g.Patterns), err)
		}
		for _, rule := range []Rule{Mixed, RowsOnly, ColsOnly, Separate} {
			p, s, err := g.Compile(Options{Rule: rule})
			calls := b * (b + 1) / 2
			if rule == Mixed {
				calls = 2 * b
			}
			if rule == Separate {
				calls = n
			}
			adds := calls*b*(b-1) + b*(n-b)
			if err != nil || s.Applications() != calls || s.KernelMultiplies != uint64(calls*n) ||
				s.ScaleMultiplies != uint64(n*b) || s.Additions != uint64(adds) ||
				s.Cost != uint64(calls*n+n*b+adds) {
				t.Fatal(err, b, rule, s, calls, adds)
			}
			if b <= 16 || rule == Mixed {
				check(t, rng, g, p, a)
			}
			if rule == Mixed {
				t.Log("n", n, "products", calls, "one-sided", b*(b+1)/2,
					"multiply", s.KernelMultiplies+s.ScaleMultiplies, "add", s.Additions,
					"retained bytes", p.RetainedBytes(), "work words", p.WorkLen(1))
			}
		}
	}
}
