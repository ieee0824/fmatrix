package levelmask

import (
	"math"
	"math/rand/v2"
	"testing"
)

func TestPack(t *testing.T) {
	r := rand.New(rand.NewPCG(577, 2585))
	for k := 1; k <= 257; k++ {
		for _, stride := range []int{1, 3, 16} {
			for mode := range 6 {
				x := make([]int32, k*stride)
				for i := range k {
					if mode == 0 || mode == 1 && i >= k-1 || mode == 2 && i > 32 || mode >= 3 && r.IntN(mode) == 0 {
						x[i*stride] = math.MinInt32
					}
				}
				w := make([]uint32, (k-1)/32+2)
				for _, transitions := range []bool{true, false} {
					for i := range w {
						w[i] = math.MaxUint32
					}
					base, other, n, runs, ok := Pack(x, k, stride, w, transitions)
					if !ok || base != x[0] || w[len(w)-1] != math.MaxUint32 {
						t.Fatal(k, mode, w)
					}
					count, starts := 0, 0
					for i := range (len(w) - 1) * 32 {
						hit := w[i/32]>>uint(i%32)&1 != 0
						if hit != (i < k && x[i*stride] != base) {
							t.Fatal(k, i, w)
						}
						if hit {
							count++
							if x[i*stride] != other {
								t.Fatal(i)
							}
							if transitions && x[(i-1)*stride] == base {
								starts++
							}
						}
					}
					if n != count || runs != starts {
						t.Fatal(k, n, runs, count, starts)
					}
				}
			}
		}
	}
	if _, _, _, _, ok := Pack([]int32{0, 2, 3}, 3, 1, make([]uint32, 1), false); ok {
		t.Fatal("third level")
	}
}
