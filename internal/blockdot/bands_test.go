package blockdot

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestBandProducts(t *testing.T) {
	r := rand.New(rand.NewPCG(53084, 1967))
	for _, k := range []int{1, 63, 64, 65, 132, 2051, 65536, 131071} {
		m := 17
		if k > 4096 {
			m = 5
		}
		for _, signed := range []bool{true, false} {
			src := make([]int8, m*k)
			x := make([]int8, k)
			for i := range x {
				x[i] = int8(r.Uint32())
			}
			x[0] = -128
			want := make([]int32, m)
			for i := range src {
				row, col := i/k, i%k
				if row < 2 || row >= 5 && row <= 10 || row%2 == 0 && col%19 != 0 {
					continue
				}
				v := int8(r.Uint32())
				if signed {
					v = int8(r.IntN(16) - 8)
				}
				if k > 65536 && row == 3 {
					v, x[col] = -128, -128
					if signed {
						v = -8
					}
				}
				src[i] = v
			}
			for i, v := range src {
				want[i/k] += int32(v) * int32(x[i%k])
			}
			for _, height := range []int{0, 1, 4, m, 1024} {
				a := slices.Clone(src)
				q, err := PackBands(a, m, k, signed, height)
				if err != nil {
					t.Fatal(err)
				}
				clear(a)
				stride := 64
				if signed {
					stride = 32
				}
				expected := 8*q.Count() + 256*q.Shared() + stride*q.Stored()
				if q.Stored() != 0 {
					if signed {
						expected += 28
					} else {
						expected += 31
					}
				}
				if expected != q.Bytes() || q.Count() < 1 || q.Count() > m || q.Shared() > q.Stored() {
					t.Fatal("dimensions", k, signed, height)
				}
				buf := make([]uint32, q.WorkLen()+1)
				dst := make([]int32, m+1)
				for i := range dst {
					dst[i] = 173
				}
				for i := range buf {
					buf[i] = 0xccaabbdd
				}
				if err = q.Mul(dst[:m], x, buf); err != nil || !slices.Equal(want, dst[:m]) ||
					dst[m] != 173 || buf[q.WorkLen()] != 0xccaabbdd {
					t.Fatal(k, signed, height, dst, want, err)
				}
				if q.Mul(dst, x, buf) != ErrShape || q.Mul(dst[:m], x[1:], buf) != ErrShape ||
					q.WorkLen() > 0 && q.Mul(dst[:m], x, buf[2:]) != ErrShape {
					t.Fatal("shape")
				}
				if k == 132 && testing.AllocsPerRun(8, func() { q.Mul(dst[:m], x, buf) }) != 0 {
					t.Fatal("allocation")
				}
			}
		}
	}
}

func TestBandZeros(t *testing.T) {
	z := make([]int8, 13*257)
	for _, height := range []int{0, 3} {
		q, err := PackBands(z, 13, 257, true, height)
		dst := make([]int32, 13)
		dst[9] = 111
		if err != nil || q.Bytes() != 8*q.Count() || q.WorkLen() != 0 || q.Mul(dst, z[:257], nil) != nil ||
			!slices.Equal(dst, make([]int32, 13)) {
			t.Fatal(height, err, dst)
		}
		z[len(z)-1] = 8
		if _, err = PackBands(z, 13, 257, true, height); err != ErrSpan {
			t.Fatal("tail")
		}
		z[len(z)-1] = 0
	}
	if _, err := PackBands(z, 13, 257, false, -1); err != ErrShape {
		t.Fatal("height")
	}
}
