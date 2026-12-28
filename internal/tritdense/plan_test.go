package tritdense

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"fmatrix/lowbit"
)

func direct(a, b []int8, m, k, n int) []int32 {
	out := make([]int32, m*n)
	for i := range m {
		for j := range n {
			var v int64
			for s := range k {
				v += int64(a[i*k+s]) * int64(b[s*n+j])
			}
			out[i*n+j] = int32(v)
		}
	}
	return out
}

func inputs(n int, r *rand.Rand) []int8 {
	a := make([]int8, n)
	for i := range a {
		a[i] = int8(r.Uint32())
	}
	a[0], a[n-1] = -128, 127
	return a
}

func TestShapes(t *testing.T) {
	r := rand.New(rand.NewPCG(11229, 943))
	for _, m := range []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 15, 16, 17, 33} {
		for _, k := range []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 15, 16, 17, 23, 24, 25, 31, 32, 33, 63, 64, 65, 127, 128, 129, 255, 256, 257} {
			a := inputs(m*k, r)
			source := slices.Clone(a)
			p, err := Pack(source, m, k)
			if err != nil || p.Bytes() != ((m+7)&^7)*((k+7)&^7) {
				t.Fatal(m, k, err)
			}
			clear(source)
			for n := 1; n <= 17; n++ {
				s, err := p.Sizes(n)
				if err != nil {
					t.Fatal(err)
				}
				w := s.Make()
				for round := range 2 {
					b := inputs(k*n, r)
					orig := slices.Clone(b)
					d := make([]int32, m*n+2)
					for j := range d {
						d[j] = 123456789
					}
					if err := p.Mul(d[1:len(d)-1], b, n, w); err != nil {
						t.Fatal(m, k, n, err)
					}
					if !slices.Equal(orig, b) || d[0] != 123456789 || d[len(d)-1] != 123456789 {
						t.Fatal("input or guard", m, k, n, round)
					}
					want := direct(a, b, m, k, n)
					for i, x := range want {
						if got := d[i+1]; got != x {
							t.Fatalf("m=%d k=%d n=%d round=%d i=%d got %d want %d", m, k, n, round, i, got, x)
						}
					}
				}
			}
		}
	}
}

func TestLowbitControls(t *testing.T) {
	r := rand.New(rand.NewPCG(381, 97))
	for _, m := range []int{7, 8, 4096, 4097} {
		for _, k := range []int{127, 128, 129} {
			a := inputs(m*k, r)
			p, err := Pack(a, m, k)
			if err != nil {
				t.Fatal(err)
			}
			tiled, err := lowbit.PackTileLeft(a, m, k, 8)
			if err != nil || tiled.Bytes() != int64(p.Bytes()) {
				t.Fatal(m, k, err)
			}
			vec, err := lowbit.PackLeft(a, m, k, 8)
			if err != nil {
				t.Fatal(err)
			}
			for _, n := range []int{1, 4, 5, 8} {
				b := inputs(k*n, r)
				dst := make([]int32, m*n)
				s, err := p.Sizes(n)
				if err != nil {
					t.Fatal(m, k, n, err)
				}
				if err := p.Mul(dst, b, n, s.Make()); err != nil {
					t.Fatal(m, k, n, err)
				}
				right, err := lowbit.NewTileWorkspace(k, n)
				if err != nil {
					t.Fatal(err)
				}
				want := make([]int32, m*n)
				if err := tiled.MulFresh(want, b, right); err != nil || !slices.Equal(dst, want) {
					t.Fatal("tile", m, k, n, err)
				}
				if n == 1 {
					clear(want)
					if err := vec.MulVec(want, b); err != nil || !slices.Equal(dst, want) {
						t.Fatal("vector", m, k, n, err)
					}
				}
			}
		}
	}
}

func TestBounds(t *testing.T) {
	for _, x := range []struct{ m, k int }{{0, 1}, {1, -1}, {1, MaxInner + 1}, {math.MaxInt, 1}, {2, 1}} {
		if _, err := Pack([]int8{1}, x.m, x.k); err != ErrShape {
			t.Fatal(x, err)
		}
	}
	const k = MaxInner
	a, b := make([]int8, k), make([]int8, 8*k)
	for i := range a {
		a[i] = -128
	}
	for i := range b {
		b[i] = -128
	}
	p, err := Pack(a, 1, k)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{1, 2, 3, 4, 5, 6, 7, 8} {
		s, _ := p.Sizes(n)
		c := make([]int32, n)
		if err := p.Mul(c, b[:n*k], n, s.Make()); err != nil {
			t.Fatal(err)
		}
		for _, v := range c {
			if v != 128*128*k {
				t.Fatal(n, v)
			}
		}
	}
	for _, n := range []int{-1, 0, math.MaxInt} {
		if _, err := p.Sizes(n); err != ErrShape {
			t.Fatal(n, err)
		}
	}
}

func TestNoAllocation(t *testing.T) {
	const m, k = 17, 129
	a := make([]int8, m*k)
	p, _ := Pack(a, m, k)
	for _, n := range []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 11, 16} {
		b, d := make([]int8, k*n), make([]int32, m*n)
		s, _ := p.Sizes(n)
		w := s.Make()
		if alloc := testing.AllocsPerRun(10, func() {
			if err := p.Mul(d, b, n, w); err != nil {
				t.Fatal(err)
			}
		}); alloc != 0 {
			t.Fatal(n, alloc)
		}
	}
}

func TestRejectBeforeWrite(t *testing.T) {
	p, _ := Pack([]int8{-128, 127}, 1, 2)
	b := make([]int8, 10)
	d := []int32{1, 2, 3, 4, 5}
	s, _ := p.Sizes(5)
	w := s.Make()
	for _, err := range []error{
		p.Mul(d, b, 5, Workspace{}), p.Mul(d, b, 5, Workspace{Right: w.Right, Output: w.Output[:s.Output-1]}),
		p.Mul(d, b, 5, Workspace{Right: w.Right[:s.Right-1], Output: w.Output}), p.Mul(d, b[:9], 5, w),
		p.Mul(d[:4], b, 5, w), p.Mul(d, b, 4, w), (*Plan)(nil).Mul(d, b, 5, w),
	} {
		if err != ErrShape || !slices.Equal(d, []int32{1, 2, 3, 4, 5}) {
			t.Fatal(err, d)
		}
	}
}
