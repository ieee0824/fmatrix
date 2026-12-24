package bilevel

import (
	"math/rand/v2"
	"slices"
	"testing"

	"fmatrix/internal/intproduct"
)

func TestFormats(t *testing.T) {
	rng := rand.New(rand.NewPCG(8126, 7315))
	for trial := range 250 {
		m, n, k := 1+rng.IntN(13), 1+rng.IntN(27), 1+rng.IntN(511)
		if trial < 67 {
			k = trial + 1
		}
		a, b := make([]int32, m*k), make([]int32, k*n)
		for side, count := range []int{m, n} {
			for i := range count {
				low, high := rng.Int32N(2000)-1000, rng.Int32N(65536)
				if i%6 == 0 {
					high = low
				}
				for j := range k {
					v := low
					if rng.IntN(3) == 0 {
						v = high
					}
					if side == 0 {
						a[i*k+j] = v
					} else {
						b[j*n+i] = v
					}
				}
			}
		}
		want := make([]int64, m*n)
		intproduct.Triple(want, a, b, m, k, n)
		for _, runs := range []bool{false, true} {
			x, e := Pack(a, k, true, runs)
			y, f := Pack(b, k, false, runs)
			if e != nil || f != nil || x.Bytes() == 0 || y.Bytes() == 0 {
				t.Fatal(e, f)
			}
			out := make([]int64, m*n)
			Mul(out, x, y)
			if !slices.Equal(out, want) {
				t.Fatal(trial, runs, k)
			}
			if trial == 9 && testing.AllocsPerRun(10, func() { Mul(out, x, y) }) != 0 {
				t.Fatal("allocation")
			}
		}
	}
	for _, runs := range []bool{false, true} {
		for _, v := range [][]int32{nil, {1, 2}, {0, 1, 2}, {3, 4, 3, 5, 3, 4}} {
			if _, err := Pack(v, 3, true, runs); err != ErrLevel {
				t.Fatal(runs, v, err)
			}
		}
	}
}
