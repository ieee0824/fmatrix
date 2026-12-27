//go:build !armprobe

package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestPocketPairs(t *testing.T) {
	r := rand.New(rand.NewPCG(159, 761))
	for l := 1; l <= 64; l++ {
		for _, nr := range []int{1, 4, 56} {
			for _, nc := range []int{0, 1, 4, 5, 8} {
				m := 1 + r.IntN(230)
				k := l + nr + nc
				a, b := make([]int8, m*k), make([]int8, k*4)
				for j := range b {
					b[j] = []int8{-128, 127, -1, 1, int8(r.Uint32())}[j%5]
				}
				for i := range m {
					x := r.IntN(l)
					y := r.IntN(nr)
					if nc > 0 && i%4 != 0 {
						c := r.IntN(nc)
						// Both values of color bit 2 share a side byte.
						y = (11*x + (c & 3)) % nr
						a[i*k+l+nr+c] = 1
					}
					a[i*k+x] = 1
					a[i*k+l+y] = 1
				}
				q, e := PackPocket(a, m, k, l, nr)
				if e != nil || q.Bytes() != m+(m+1)/2+4*l || q.WorkLen4() != 0 {
					t.Fatal(m, k, l, nr, e)
				}
				want := make([]int32, 4*m+2)
				want[0], want[len(want)-1] = 1729, -503
				for i, x := range a {
					if x != 0 {
						for j := range 4 {
							want[1+(i/k)*4+j] += int32(b[(i%k)*4+j])
						}
					}
				}
				clear(a)
				for _, mul := range []func([]int32, []int8, []uint32) error{q.Mul4, q.MulGo4} {
					got := slices.Clone(want)
					clear(got[1 : len(got)-1])
					if err := mul(got[1:len(got)-1], b, nil); err != nil || !slices.Equal(got, want) {
						t.Fatal(m, k, l, nr, err, got, want)
					}
					if mul(got, b, nil) != ErrShape || mul(got[1:len(got)-1], b[1:], nil) != ErrShape {
						t.Fatal("shape")
					}
				}
			}
		}
	}
}

func TestPocketLimits(t *testing.T) {
	const l, nr, nc = 64, 56, 8
	const k = l + nr + nc
	a := make([]int8, k*9)
	for i := range 9 {
		a[i*k+63], a[i*k+l+55-(i%4)], a[i*k+l+nr+i%8] = 1, 1, 1
	}
	a[8*k+l+55], a[8*k+l] = 0, 1
	p, err := PackPocket(a[:8*k], 8, k, l, nr)
	if err != nil || p.Bytes() != 12+256 {
		t.Fatal(err)
	}
	if _, err := PackPocket(a, 9, k, l, nr); err != ErrPaintCompact {
		t.Fatal(err)
	}
	for _, d := range [][4]int{{-1, k, l, nr}, {9, k, 65, 55}, {9, k, 63, 57}, {9, k, 63, 56}, {9, k, 0, 56}, {9, k, 64, 0}, {9, k - 1, 64, 56}} {
		if _, e := PackPocket(a, d[0], d[1], d[2], d[3]); e != ErrShape {
			t.Fatal(d, e)
		}
	}
	for _, pos := range []int{0, 63, 65, 119, 121, 126} {
		tmp := slices.Clone(a[:k])
		tmp[pos] ^= 1
		if _, e := PackPocket(tmp, 1, k, l, nr); e != ErrShape {
			t.Fatal(pos, e)
		}
	}
	if (*PocketPlan)(nil).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil")
	}
}
