package tritcarry

import (
	"slices"
	"testing"
)

func TestShortProjections(t *testing.T) {
	var used [256]bool
	for x := range 243 {
		var a [5]int
		v, p := x, 0
		for i, w := range [5]int{1, 3, 9, 27, 84} {
			a[i] = v%3 - 1
			p += w * a[i]
			v /= 3
		}
		if p < -124 || p > 124 || used[uint8(p)] {
			t.Fatal("collision", x, p)
		}
		used[uint8(p)] = true
		for b := -128; b <= 127; b++ {
			var s [5]int32
			for j, y := range projectShort(int8(p)) {
				s[j] = int32(y) * int32(b)
			}
			for j, y := range recoverShort(s[0], s[1], s[2], s[3], s[4]) {
				if int(y) != a[j]*b {
					t.Fatal(x, p, j, b, a, y)
				}
			}
		}
	}
}

func TestOverlappingGroups(t *testing.T) {
	for _, size := range [][2]int{{1, 128}, {8, 256}, {9, 128}, {10, 128}, {17, 384}, {18, 128}, {19, 128}, {20, 128}, {28, 256}, {29, 256}, {78, 384}, {79, 384}, {80, 256}, {509, 128}, {19, MaxInner}} {
		m, k := size[0], size[1]
		a := make([]int8, m*k)
		seed := uint32(2729)
		draw := func() uint32 { seed = 1664525*seed + 1013904223; return seed >> 8 }
		for i := range a {
			a[i] = int8(draw()%3) - 1
		}
		if k == MaxInner {
			for i := range a {
				a[i] = -1
			}
		}
		for _, n := range []int{4, 6, 8} {
			b := make([]int8, k*n)
			for i := range b {
				b[i] = int8(draw())
			}
			if k == MaxInner {
				for i := range b {
					b[i] = -128
				}
			}
			want := make([]int32, m*n)
			for i := range m {
				for j := range k {
					for h := range n {
						want[i*n+h] += int32(a[i*k+j]) * int32(b[j*n+h])
					}
				}
			}
			for _, code := range []WideCode{Six, Half87, Half84} {
				for _, on := range []bool{false, true} {
					p, err := PackColumns(a, m, k, code, on)
					if err != nil {
						t.Fatal(err)
					}
					use := on && m >= 18 && m%10 >= 8
					length := 2*(m/10)*k + (m%10)*(k/4)
					if use {
						length = 2 * (m/10 + 1) * k
					}
					if p.overlap != use || p.Bytes() != length || p.BackingBytes() != length || length > m*k/4 {
						t.Fatal(size, n, code, on, p.Bytes())
					}
					w := make([]int8, p.WorkLen(n))
					backing := make([]int32, m*n+2)
					dst := backing[1 : len(backing)-1]
					for i := range backing {
						backing[i] = -473
					}
					if p.Mul(dst, b, n, w) != nil || !slices.Equal(dst, want) || backing[0] != -473 || backing[len(backing)-1] != -473 {
						t.Fatal("wrong multiply", size, code, n, on)
					}
					if use && k <= 384 && testing.AllocsPerRun(3, func() {
						if p.Mul(dst, b, n, w) != nil {
							panic("failed")
						}
					}) != 0 {
						t.Fatal("allocation")
					}
				}
			}
		}
	}
	a := make([]int8, 19*128)
	if _, err := PackColumns(a, 19, 128, 255, true); err != ErrShape {
		t.Fatal(err)
	}
	for _, code := range []WideCode{Six, Half87, Half84} {
		for _, idx := range []int{0, 9 * 128, 11 * 128, len(a) - 1} {
			a[idx] = -128
			if _, err := PackColumns(a, 19, 128, code, true); err != ErrTrit {
				t.Fatal(code, idx)
			}
			a[idx] = 0
		}
	}
}
