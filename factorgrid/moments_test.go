package factorgrid

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

// Direct Pascal triangle, without using the combination helper.
func smallPascal(n, j int) int64 {
	var a [33]int64
	a[0] = 1
	for i := 1; i <= n; i++ {
		for p := i; p > 0; p-- {
			a[p] += a[p-1]
		}
	}
	return a[j]
}
func TestMoments(t *testing.T) {
	rng := rand.New(rand.NewPCG(280, 8))
	count := 0
	for k := 2; k <= 11; k++ {
		for r := 1; r <= k/2; r++ {
			masks := layerMasks(k, r)
			m := len(masks)
			for d := 0; d < r; d++ {
				u, ok := planMoments(k, r, d)
				if !ok {
					t.Fatal(k, r, d)
				}
				slots := make([]int, d+1)
				matrix := make([]int64, (d+1)*m*m)
				for j := range slots {
					slots[j] = j
					for a, x := range masks {
						for b, y := range masks {
							matrix[(j*m+a)*m+b] = smallPascal(bits.OnesCount(uint(x&y)), j)
						}
					}
				}
				scratch := make([]int64, u.work)

				for _, tr := range []bool{false, true} {
					in, out := m, (d+1)*m
					if tr {
						in, out = out, in
					}
					const width = 3
					x, y := make([]int64, width*in), make([]int64, width*out)
					for i := range x {
						x[i] = int64(rng.Uint64())
					}
					for i := range scratch {
						scratch[i] = int64(rng.Uint64())
					}
					for i := range width {
						if tr {
							u.reduce(&bandStream{data: y, width: width, col: i}, x, width, i, scratch)
						} else {
							u.expand(y, x, width, i, slots, scratch)
						}
					}
					want := reference(matrix, x, (d+1)*m, m, width, tr)
					if !slices.Equal(y, want) {
						t.Fatal(k, r, d, tr)
					}
					count += len(y)
				}
			}
		}
	}
	u, ok := planMoments(16, 6, 4)
	if !ok || u.adds != 186925 {
		t.Fatal(ok, u)
	}
	t.Log(count, "values", u.work, "example words")
}
