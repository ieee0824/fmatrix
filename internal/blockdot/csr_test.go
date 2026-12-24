package blockdot

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestCSR(t *testing.T) {
	r := rand.New(rand.NewPCG(16724, 995))
	for _, k := range []int{1, 7, 8, 9, 15, 16, 17, 31, 32, 33, 63, 64, 65, 65535, 65536, 65537, 131071} {
		const m = 13
		for mis := range 4 {
			x := make([]int8, k)
			for j := range x {
				x[j] = int8(r.Uint32())
			}
			a := make([]int8, m*k+mis)[mis:]
			want := make([]int32, m)
			n := 0
			for j := range a {
				i, pos := j/k, j%k
				if i == 0 || i == m-1 || (i <= 8 && pos < i*3 && pos > 0) || i > 8 && pos != k-1 && pos != 65535 && pos != 65536 {
					continue
				}
				a[j] = int8(r.Uint32())
				if a[j] != 0 {
					n++
				}
				want[i] += int32(a[j]) * int32(x[pos])
			}
			q, err := PackCSR(a, m, k)
			if err != nil || q.Nonzeros() != n || q.Bytes() != 4*(m*((k+65535)/65536)+n) {
				t.Fatal("space", err, k)
			}
			clear(a)
			dst := make([]int32, m+1)
			dst[m] = 71
			if q.Mul(dst[:m], x) != nil || !slices.Equal(dst[:m], want) || dst[m] != 71 {
				t.Fatal(k, dst, want)
			}
			if q.Mul(dst, x) != ErrShape || q.Mul(dst[:m], x[1:]) != ErrShape {
				t.Fatal("shape")
			}
			if k == 65 && testing.AllocsPerRun(10, func() { q.Mul(dst[:m], x) }) != 0 {
				t.Fatal("allocation")
			}
		}
	}
}

func TestCSRZeroAndRange(t *testing.T) {
	for _, v := range []int8{-128, 127, 0} {
		x := make([]int8, 131071)
		for i := range x {
			x[i] = v
		}
		q, err := PackCSR(x, 1, len(x))
		dst := []int32{33}
		if err != nil || q.Mul(dst, x) != nil || dst[0] != int32(v)*int32(v)*131071 {
			t.Fatal(err, dst)
		}
	}
	if _, err := PackCSR(make([]int8, 131072), 1, 131072); err != ErrShape {
		t.Fatal("too long")
	}
	var q *CSR
	if q.Mul(nil, nil) != ErrShape {
		t.Fatal("nil")
	}
}
