package factorgrid

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestRedirectPairs(t *testing.T) {
	checkPairPrograms(t, RedirectPairs, 3, 2)
	rng := rand.New(rand.NewPCG(254, 32))
	for r := 3; r <= 5; r++ {
		a, x, y := plantedLayer(rng, 2*r, r, 2, 0, 0)
		p, err := CompileJohnsonMethod(a, len(x), len(y), RedirectPairs)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := CompileJohnsonMethod(a, len(x), len(y), SplitPairs)
		if p.Stats() != b.Stats() || p.WorkLen() != b.WorkLen() || p.RetainedBytes() != b.RetainedBytes() {
			t.Fatal(r, p.Stats(), b.Stats())
		}
		basisCheck(t, a, len(x), p)
	}
	for _, c := range []struct {
		k, r int
		q    int64
	}{{7, 3, 2}, {6, 3, 3}, {4, 2, 2}} {
		a, x, y := plantedLayer(rng, c.k, c.r, c.q, 0, 0)
		if _, err := CompileJohnsonMethod(a, len(x), len(y), RedirectPairs); err != ErrLayerMethod {
			t.Fatal(c, err)
		}
	}
}

// Check the two routes on larger layers without even allocating
// their dense matrices. Poison every scratch position independently.
func TestRedirectLayers(t *testing.T) {
	rng := rand.New(rand.NewPCG(254, 1033))
	for q := 2; q <= 8; q++ {
		h, n := 2*q+1, 1
		for j := 1; j <= q; j++ {
			n = n * (h - j + 1) / j
		}
		b, ok := combinations(h, q, n)
		if !ok {
			t.Fatal(q)
		}
		f := b.inclusion()
		p := Johnson{method: SplitPairs, r: q + 1, n: 2 * n, q: 2, f: f}
		d := p
		d.method = RedirectPairs
		x, y := make([]int64, p.WorkLen()), make([]int64, d.WorkLen())
		for range 8 {
			for i := range x {
				x[i] = int64(rng.Uint64())
				y[i] = int64(rng.Uint64())
			}
			copy(y[:n], x[:n])
			copy(y[f.size:f.size+n], x[f.size:f.size+n])
			p.transform(x)
			d.transform(y)
			for _, i := range []int{0, f.size} {
				if !slices.Equal(x[i:i+n], y[i:i+n]) {
					t.Fatal(q, n, i)
				}
			}
		}
	}
}
