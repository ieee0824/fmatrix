package tritdense

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestRows(t *testing.T) {
	g := rand.New(rand.NewPCG(20261229, 28))
	for _, m := range []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 11, 17, 29, 128} {
		for _, k := range []int{1, 7, 30, 31, 32, 33, 47, 63, 64, 65, 96, 127, 128, 161, 512, 1024} {
			for _, n := range []int{1, 2} {
				a, b := inputs(m*k+2, g), inputs(k*n+2, g)
				aa, bb := slices.Clone(a), slices.Clone(b)
				d := make([]int32, m*n+2)
				for i := range d {
					d[i] = -0x543210
				}
				left, right := a[1:1+m*k], b[1:1+k*n]
				want := direct(left, right, m, k, n)
				for range 2 {
					if err := MulRows(d[1:1+m*n], left, right, m, k, n); err != nil {
						t.Fatal(err)
					}
					if d[0] != -0x543210 || d[len(d)-1] != -0x543210 || !slices.Equal(aa, a) || !slices.Equal(bb, b) || !slices.Equal(d[1:1+m*n], want) {
						t.Fatal("bad write or result", m, k, n)
					}
				}
			}
		}
	}
}

func TestRowsLimits(t *testing.T) {
	const m, k = 7, MaxInner
	a := make([]int8, m*k)
	b := make([]int8, k*2)
	for i := range a {
		a[i] = -128
	}
	for i := range b {
		b[i] = -128
	}
	for _, n := range []int{1, 2} {
		out := make([]int32, m*n)
		if err := MulRows(out, a, b[:n*k], m, k, n); err != nil {
			t.Fatal(err)
		}
		for _, x := range out {
			if x != k*16384 {
				t.Fatal(x)
			}
		}
		for _, args := range [][3]int{{m + 1, k, n}, {m, k + 1, n}, {-1, k, n}, {m, -1, n}, {m, k, -1}, {math.MaxInt, k, n}, {m, math.MaxInt, n}, {m, k, 3}} {
			if err := MulRows(out, a, b[:n*k], args[0], args[1], args[2]); err != ErrShape {
				t.Fatal(args, err)
			}
		}
		if out[0] != k*16384 {
			t.Fatal("invalid call wrote to dst")
		}
		if alloc := testing.AllocsPerRun(10, func() {
			if err := MulRows(out, a, b[:n*129], m, 129, n); err != ErrShape {
				panic("input length")
			}
			if err := MulRows(out, a[:m*129], b[:n*129], m, 129, n); err != nil {
				panic(err)
			}
		}); alloc != 0 {
			t.Fatal(alloc)
		}
	}
}
