package factorgrid

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestStreamIntervals(t *testing.T) {
	rng := rand.New(rand.NewPCG(250, 614))
	total, intervals := 0, 0
	for _, k := range []int{2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 65, 96, 320} {
		n := 1
		for r := 1; r <= k/2; r++ {
			n = n * (k + 1 - r) / r
			if n > 150000 {
				break
			}
			b, ok := combinations(k, r, n)
			if !ok {
				t.Fatal(k, r, n)
			}
			f := b.inclusion()
			if len(f.runs) != 2*b.at(k, r-1)+b.at(k-1, r-1)-r-1 {
				t.Fatal(k, r, len(f.runs))
			}
			x, y := make([]int64, f.size), make([]int64, f.size)
			off, stack, tri := make([]int64, r+1), make([]int64, r+1), make([]int64, (r+1)*(r+2)/2)
			for _, reverse := range []bool{false, true} {
				for i := range x {
					x[i] = int64(rng.Uint64())
				}
				copy(y, x)
				for i, a := range f.offset {
					off[i] = int64(a)
					stack[i] = int64(rng.Uint64())
				}
				for i := range tri {
					tri[i] = int64(rng.Uint64())
				}
				if reverse {
					f.up(x)
					streamUp(y, off, stack, tri, k)
				} else {
					f.down(x)
					streamDown(y, off, stack, tri, k)
				}
				if !slices.Equal(x, y) {
					t.Fatal("different transform", k, r, reverse)
				}
				for i, a := range f.offset {
					if off[i] != int64(a) {
						t.Fatal("offset", k, r, reverse, i)
					}
				}
				total++
				intervals += len(f.runs)
			}
		}
	}
	t.Log("transforms", total, "intervals", intervals)
}
