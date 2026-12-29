package factorgrid

import (
	"math"
	"math/bits"
	"math/rand/v2"
	"testing"
)

func radialFixture(rng *rand.Rand, k int, weights []uint64, mextra, nextra int) ([]int64, []int, []int) {
	masks := layerMasks(k, len(weights)-1)
	x := copyLabels(rng, len(masks), mextra)
	y := copyLabels(rng, len(masks), nextra)
	out := make([]int64, len(x)*len(y))
	for i, u := range x {
		for j, v := range y {
			d := bits.OnesCount(uint(masks[u] &^ masks[v]))
			z := uint64((2+i%5)*(3+j%7)) * weights[d]
			out[i*len(y)+j] = signed(z, (i%4 == 0) != (j%5 == 1))
		}
	}
	return out, x, y
}

func TestPrimitiveLevel(t *testing.T) {
	rng := rand.New(rand.NewPCG(242, 707))
	count := 0
	for k := 2; k <= 10; k++ {
		for r := 1; r <= k/2; r++ {
			for _, w := range [][]uint64{{5, 3, 2, 6, 9, 7}, {3, 11, 3, 11, 3, 11}} {
				a, x, y := radialFixture(rng, k, w[:r+1], k, 2*k)
				v, err := source(a, len(x), len(y))
				if err != nil {
					t.Fatal(err)
				}
				z, ok := v.level()
				if !ok {
					t.Fatal(k, r, w)
				}
				masks := layerMasks(k, r)
				for i, u := range x {
					for j, b := range y {
						d := bits.OnesCount(uint(masks[u] &^ masks[b]))
						if z.cell(i, j) != w[d] || z.rowscale[i] != uint64(2+i%5) || z.colscale[j] != uint64(3+j%7) {
							t.Fatal(k, r, i, j)
						}
						count++
					}
				}
			}
		}
	}
	t.Log("checked normalized cells", count)
	a := []int64{math.MinInt64, math.MinInt64, -1, -1}
	v, _ := source(a, 2, 2)
	z, ok := v.level()
	if !ok || z.rowscale[0] != 1<<63 || z.rowscale[1] != 1 || z.cell(1, 0) != 1 {
		t.Fatal(z, ok)
	}
	v, _ = source([]int64{math.MinInt64, -1, -1, math.MinInt64}, 2, 2)
	z, ok = v.level()
	if !ok || z.cell(0, 0) != 1<<63 || z.cell(1, 0) != 1 {
		t.Fatal(z, ok)
	}
	for _, a := range [][]int64{{1, 2, 3, 4}, {2, 2, 1, 9}} {
		v, _ = source(a, 2, 2)
		if _, ok := v.level(); ok {
			t.Fatal(a)
		}
	}
}
func TestMiddleRatio(t *testing.T) {
	const b = uint64(1) << 63
	for _, s := range []struct{ lo, hi, want fraction }{
		{fraction{1, b}, fraction{1, b}, fraction{1, b}},
		{fraction{b, b - 1}, fraction{b, b - 1}, fraction{b, b - 1}},
		{fraction{1, 27}, fraction{12, 1}, fraction{2, 3}},
		{fraction{b, 1}, fraction{1, b}, fraction{1, 1}},
	} {
		x, ok := middleRatio(s.lo, s.hi)
		if !ok || x != s.want {
			t.Fatal(s, x, ok)
		}
	}
	for i := uint64(1); i <= 75; i++ {
		for j := uint64(1); j <= 75; j++ {
			x, ok := middleRatio(fraction{i, 1}, fraction{j, 1})
			r := uint64(math.Sqrt(float64(i * j)))
			if ok != (r*r == i*j) || ok && x != (fraction{r, 1}) {
				t.Fatal(i, j, x, ok)
			}
		}
	}
}
