package tritcarry

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestFringeDigits(t *testing.T) {
	var seen [256]bool
	for index := range 81 {
		id := index
		var a [4]int32
		var p int8
		for i := range a {
			a[i] = int32(id%3) - 1
			id /= 3
			p = 4*p + int8(a[i])
		}
		if seen[uint8(p)] {
			t.Fatal("duplicate", a)
		}
		seen[uint8(p)] = true
		round := func(v int8, s uint) int32 { return (int32(v) + (1 << (s - 1))) >> s }
		u, v, w := round(p, 6), round(p, 4), round(p, 2)
		if [4]int32{u, v - 4*u, w - 4*v, int32(p) - 4*w} != a ||
			[4]int32{u, round(p<<2, 6), round(p<<4, 6), int32(p<<6) >> 6} != a ||
			int32(p<<4) != 64*a[2]+16*a[3] {
			t.Fatal("projection", p, a)
		}
	}
	for h := 1; h <= 4; h++ {
		const k = 256
		var used [4 * k]int
		for i := range h * k / 4 {
			for _, pos := range fringeOffsets(i, h, k) {
				used[pos]++
			}
		}
		for j, v := range used {
			if j < h*k && v != 1 || j >= h*k && v != 0 {
				t.Fatal("cover", h, j, v)
			}
		}
	}
}

func fringeReference(dst []int32, a, b []int8, k, n int) {
	clear(dst)
	for i, x := range a {
		for j := range n {
			dst[i/k*n+j] += int32(x) * int32(b[(i%k)*n+j])
		}
	}
}

func TestFringeProducts(t *testing.T) {
	g := rand.New(rand.NewPCG(20261229, 36))
	for _, k := range []int{128, 384, 2048, MaxInner} {
		for m := 1; m <= 54; m++ {
			if k == MaxInner && m > 4 && m != 35 {
				continue
			}
			a := make([]int8, m*k)
			for j := range a {
				if k == MaxInner {
					a[j] = 1 - 2*int8(m%2)
				} else {
					a[j] = int8(g.IntN(3)) - 1
				}
			}
			in := slices.Clone(a)
			p, err := PackFringe(in, m, k)
			if err != nil {
				t.Fatal(m, k, err)
			}
			clear(in)
			if size := m/18*4*k + (m%18)*(k/4); p.Bytes() != size || p.BackingBytes() != size {
				t.Fatal("plan size", m, k)
			}
			before := slices.Clone(p.data)
			for _, n := range []int{1, 2, 4} {
				size := 0
				if m >= 18 && n == 4 {
					size = 4 * k
				}
				if p.WorkLen(n) != size {
					t.Fatal(m, k, n, "work")
				}
				w, b := make([]int8, size), make([]int8, k*n)
				buf, want := make([]int32, m*n+2), make([]int32, m*n)
				buf[0], buf[len(buf)-1] = 1301, -1301
				dst := buf[1 : len(buf)-1 : len(buf)-1]
				for j := range b {
					b[j] = int8(g.Uint32())
					if k == MaxInner || j%n == 1 {
						b[j] = -128
					}
					if j%n == 2 {
						b[j] = 127
					}
				}
				fringeReference(want, a, b, k, n)
				for _, mul := range []func([]int32, []int8, int, []int8) error{p.Mul, p.MulChunked, p.MulApart, p.MulPairs, p.MulTogether} {
					for j := range dst {
						dst[j] = 0x6271997
					}
					if err := mul(dst, b, n, w); err != nil || !slices.Equal(dst, want) {
						t.Fatal("answer", m, k, n, err)
					}
					if buf[0] != 1301 || buf[len(buf)-1] != -1301 || !slices.Equal(before, p.data) {
						t.Fatal("guard", m, k, n)
					}
					if mul(dst[1:], b, n, w) != ErrShape || mul(dst, b[1:], n, w) != ErrShape ||
						size > 0 && mul(dst, b, n, w[1:]) != ErrShape {
						t.Fatal("shape")
					}
					if k == 384 && testing.AllocsPerRun(3, func() {
						if mul(dst, b, n, w) != nil {
							panic("mul")
						}
					}) != 0 {
						t.Fatal("allocated", m, n)
					}
				}
			}
		}
	}
}

func TestFringeRejection(t *testing.T) {
	for _, p := range []*FringePlan{nil, {}} {
		if p.Mul(nil, nil, 1, nil) != ErrShape || p.MulChunked(nil, nil, 1, nil) != ErrShape ||
			p.MulApart(nil, nil, 1, nil) != ErrShape || p.MulPairs(nil, nil, 1, nil) != ErrShape ||
			p.MulTogether(nil, nil, 1, nil) != ErrShape {
			t.Fatal("empty")
		}
	}
	for _, s := range [][2]int{{0, 128}, {1, 127}, {2, 128}, {-1, 128}, {1, MaxInner + 128}} {
		if _, err := PackFringe(make([]int8, 128), s[0], s[1]); err != ErrShape {
			t.Fatal("shape", s)
		}
	}
	for m := 1; m <= 4; m++ {
		a := make([]int8, 128*m)
		for i := range a {
			for _, bad := range []int8{-128, -2, 2, 127} {
				a[i] = bad
				if _, err := PackFringe(a, m, 128); err != ErrTrit {
					t.Fatal("invalid", i, m, bad)
				}
			}
			a[i] = 0
		}
	}
	a := make([]int8, 128*19)
	a[17*128] = -128
	if _, err := PackFringe(a, 19, 128); err != ErrTrit {
		t.Fatal("bulk")
	}
	a[17*128] = 0
	p, err := PackFringe(a, 19, 128)
	if err != nil || p.Mul(make([]int32, 57), make([]int8, 384), 3, nil) != ErrShape {
		t.Fatal("columns")
	}
}
