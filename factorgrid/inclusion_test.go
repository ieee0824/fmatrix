package factorgrid

import (
	"math/rand/v2"
	"testing"
)

func TestInclusionRuns(t *testing.T) {
	rng := rand.New(rand.NewPCG(231, 39))
	cases := 0
	for k := 2; k <= 13; k++ {
		for r := 1; r <= k/2; r++ {
			masks := layerMasks(k, r)
			n := len(masks)
			b, ok := combinations(k, r, n)
			if !ok {
				t.Fatal(k, r)
			}
			f := b.inclusion()
			down, up := 0, 0
			for _, z := range f.runs {
				if z.src >= 0 {
					down += z.n
					if z.dst < 0 {
						down--
					}
				}
				up += z.n
			}
			low := f.size - n
			if len(f.runs) > 3*low-r-1 || down != (k-r)*low || up != (k-r+1)*low {
				t.Fatal(k, r, low, down, up, len(f.runs))
			}
			var all []int
			for v := r; v >= 0; v-- {
				if f.offset[v] != len(all) {
					t.Fatal("order", f.offset)
				}
				all = append(all, layerMasks(k, v)...)
			}
			x, y := make([]int64, len(all)), make([]int64, len(all))
			for i := range x {
				x[i] = int64(rng.Uint64())
				y[i] = int64(rng.Uint64())
			}
			wantX, wantY := make([]int64, len(all)), make([]int64, n)
			for i, s := range all {
				for j, u := range masks {
					if u&s == s {
						wantX[i] += x[j]
						wantY[j] += y[i]
					}
				}
			}
			f.down(x)
			f.up(y)
			for i, z := range wantX {
				if x[i] != z {
					t.Fatal("include", k, r, i)
				}
			}
			for i, z := range wantY {
				if y[i] != z {
					t.Fatal("transpose", k, r, i)
				}
			}
			cases++
		}
	}
	t.Log("two directions, layers", cases)
}
