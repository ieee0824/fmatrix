//go:build chainbench && !purego

package blockdot

import (
	"math/rand/v2"
	"slices"
	"testing"

	"golang.org/x/sys/cpu"
)

func TestSchedules(t *testing.T) {
	if !cpu.ARM64.HasASIMDDP {
		t.Skip("no ASIMDDP")
	}
	rng := rand.New(rand.NewPCG(863, 915))
	for _, k := range []int{1, 5, 63, 384, 1536, 8191, 8192, 8193, 16401, 131071} {
		const m = 37
		a, b := make([]int8, m*k), make([]int8, k*4+3)[3:]
		for i := range b {
			b[i] = int8(rng.Uint32())
		}
		for i := range m {
			for j := range k {
				if (i < 19 && j%17 == 0 && j/17 < i) ||
					(i >= 19 && (rng.IntN(20) < i-19 || i%2 == 0 && j%512 < 113)) {
					a[i*k+j] = int8(rng.Uint32()) | 1
				}
			}
		}
		want := oracle4(a, b, m, k)
		for _, small := range []bool{false, true} {
			p, err := PackChain4(a, m, k, false, small)
			if err != nil {
				t.Fatal(err)
			}
			w := make([]uint32, p.WorkLen4()+1)[1:]
			if p.Right4(b, w) != nil {
				t.Fatal("right")
			}
			guard := make([]int32, m*4+2)
			dst := guard[1 : 4*m+1]
			all, n, err := p.BenchSchedules4(dst, w)
			if err != nil || len(all) != 5 || k >= 384 && n < 36 {
				t.Fatal("missing kernel or groups", n, err)
			}
			for name, f := range all {
				for i := range guard {
					guard[i] = 1721
				}
				f()
				if !slices.Equal(dst, want) || guard[0] != 1721 || guard[len(guard)-1] != 1721 {
					t.Fatalf("k=%d small=%v method=%s got %v, want %v", k, small, name, dst, want)
				}
				if testing.AllocsPerRun(2, f) != 0 {
					t.Fatal("allocation")
				}
			}
		}
	}
}
