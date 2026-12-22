//go:build benchcontrol

package lowbit

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestExtractedControls(t *testing.T) {
	rng := rand.New(rand.NewPCG(8161, 1994))
	for _, k := range []int{1, 15, 16, 17, 63, 64, 127, 128, 129, 1899, 4096, 131071} {
		for _, n := range []int{1, 3, 5} {
			m := 24
			if k > 4096 {
				m = 8
			}
			a, b := make([]int8, m*k), make([]int8, k*n)
			for i := range a {
				a[i] = int8(rng.IntN(16) - 8)
				if i < k || k > 4096 {
					a[i] = -8
				}
			}
			for i := range b {
				b[i] = int8(rng.Uint32())
				if i%n == 0 {
					b[i] = -128
				}
			}
			l, _ := PackLeft(a, m, k, 4)
			p, err := l.Conventional()
			if err != nil {
				t.Fatal(err)
			}
			x, _ := PackRight(b, k, n, 8)
			all := make([]int32, m*n+2)
			all[0], all[1+m*n] = 271, -327
			got, want := all[1:m*n+1], make([]int32, m*n)
			for i := range want {
				for t := range k {
					want[i] += int32(a[i/n*k+t]) * int32(b[t*n+i%n])
				}
			}
			if n == 1 {
				if err := l.MulScalarTail(got, b); err != nil || !slices.Equal(got, want) {
					t.Fatal("scalar tail", k, err)
				}
			}
			work := make([]int8, p.WorkBytes()+2)
			work[0], work[len(work)-1] = 57, -39
			for mode, run := range []func() error{
				func() error { return p.Mul(got, x, false) },
				func() error { return p.Mul(got, x, true) },
				func() error { return p.ExpandMul(got, x, work[1:len(work)-1]) },
			} {
				clear(got)
				if err := run(); err != nil || !slices.Equal(got, want) {
					t.Fatal("control", k, n, mode, err)
				}
				if all[0] != 271 || all[1+m*n] != -327 || work[0] != 57 || work[len(work)-1] != -39 {
					t.Fatal("guard", k, n, mode)
				}
			}
		}
	}
	if _, err := (&Left{m: 8, k: 131072, width: 4}).Conventional(); err != ErrRange {
		t.Fatal("overflow guard")
	}
}

func TestScaledConventional(t *testing.T) {
	rng := rand.New(rand.NewPCG(630, 782))
	const m = 24
	for _, k := range []int{16, 32, 48, 128, 1280, 4096, 4480, 8192} {
		a, x := make([]int8, m*k), make([]int8, k)
		for i := range a {
			a[i] = int8(rng.IntN(16) - 8)
		}
		for i := range x {
			x[i] = int8(rng.Uint32())
		}
		l, _ := PackLeft(a, m, k, 4)
		e, err := l.Conventional()
		if err != nil {
			t.Fatal(err)
		}
		for _, g := range []int{16, 32, 64, 128, 512, k} {
			if g > k {
				continue
			}
			groups := 1 + (k-1)/g
			alpha := make([]float32, m*groups)
			for i := range alpha {
				alpha[i] = rng.Float32()
			}
			s, _ := l.WithScales(g, alpha)
			control, err := e.WithScales(g, alpha)
			if err != nil || control.Bytes() != e.Bytes()+int64(len(alpha)*4) {
				t.Fatal("control", err)
			}
			got := make([]float32, m)
			want := make([]float32, m)
			sums := make([]int32, groups)
			if err := s.MulVecSplit(want, x, sums); err != nil {
				t.Fatal(err)
			}
			if err := s.MulVec(got, x, nil, sums); err != nil || !slices.Equal(want, got) {
				t.Fatal("different group order", k, g, err)
			}
			clear(got)
			if err := control.MulVec(got, x); err != nil || !slices.Equal(want, got) {
				t.Fatal("control", k, g, err, want, got)
			}
			if control.FixedConversion(got, x) != nil || !slices.Equal(want, got) {
				t.Fatal("fixed point conversion", k, g)
			}
			quad, err := control.Quad()
			if err != nil || quad.MulVec(got, x) != nil || !slices.Equal(got, want) {
				t.Fatal("quad control", k, g, err)
			}
			if testing.AllocsPerRun(2, func() { control.MulVec(got, x); s.MulVecSplit(got, x, sums) }) != 0 {
				t.Fatal("allocation")
			}
		}
	}
}
