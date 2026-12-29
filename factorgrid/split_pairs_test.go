package factorgrid

import (
	"math/rand/v2"
	"testing"
)

// Checking every basis vector checks the reconstructed signed operator
// itself. Use poisoned work repeatedly and include nontrivial permutations.
func basisCheck(t *testing.T, a []int64, n int, p *Johnson) {
	t.Helper()
	x, y, w := make([]int64, n), make([]int64, n), make([]int64, p.WorkLen())
	for i := range w {
		w[i] = int64(^uint64(i))
	}
	for j := range x {
		x[j] = 1
		if err := p.Mul(y, x, 1, w); err != nil {
			t.Fatal(err)
		}
		for i, v := range y {
			if v != a[i*n+j] {
				t.Fatal(p.r, p.q, i, j, v, a[i*n+j])
			}
		}
		x[j] = 0
	}
}
func TestSplitPairs(t *testing.T) {
	checkPairPrograms(t, SplitPairs, 2, 2)
	rng := rand.New(rand.NewPCG(240, 638))
	for _, c := range []struct{ r, n, adds, mults int }{{2, 6, 20, 1}, {3, 20, 111, 6}, {4, 70, 608, 30}, {5, 252, 3156, 140}} {
		a, _, _ := plantedLayer(rng, 2*c.r, c.r, 2, 0, 0)
		p, err := CompileJohnsonMethod(a, c.n, c.n, SplitPairs)
		if err != nil {
			t.Fatal(c, err)
		}
		basisCheck(t, a, c.n, p)
		s := p.Stats()
		if s.Additions != c.adds || s.Multiplies != c.mults+2*c.n {
			t.Fatal(c, s)
		}
		if c.r > 2 {
			b, _ := CompileJohnsonMethod(a, c.n, c.n, PrunedPairs)
			d := b.Stats()
			saved := d.Additions + d.Multiplies - s.Additions - s.Multiplies
			if saved != 4*(p.f.size-p.f.offset[c.r-3]) || p.RetainedBytes() != b.RetainedBytes() || p.WorkLen() != b.WorkLen() {
				t.Fatal(c, s, d)
			}
		}
	}
	for _, c := range []struct{ k, r int }{{2, 1}, {7, 3}} {
		a, x, y := plantedLayer(rng, c.k, c.r, 2, 0, 0)
		if _, err := CompileJohnsonMethod(a, len(x), len(y), SplitPairs); err != ErrLayerMethod {
			t.Fatal(c, err)
		}
	}
}
