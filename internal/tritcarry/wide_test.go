package tritcarry

import (
	"slices"
	"testing"
)

func TestHalfProducts(t *testing.T) {
	var used [256]bool
	for x := range 243 {
		h := x
		var a [5]int32
		p := 0
		for j, w := range [5]int{1, 3, 9, 27, 87} {
			a[j] = int32(h%3 - 1)
			h /= 3
			p += int(a[j]) * w
		}
		if p < -127 || p > 127 || used[uint8(p)] {
			t.Fatal("collision", x, p)
		}
		used[uint8(p)] = true
		for b := int32(-128); b <= 127; b++ {
			var s [5]int32
			for j, q := range projectFive(int8(p)) {
				s[j] = int32(q) * b
			}
			y := recoverFive(s[0], s[1], s[2], s[3], s[4])
			for j, v := range y {
				if v != a[j]*b {
					t.Fatal(x, a, p, b, j, v)
				}
			}
		}
	}
}

func TestWideProducts(t *testing.T) {
	for _, shape := range [][2]int{{1, 128}, {7, 256}, {9, 384}, {10, 128}, {11, 128}, {12, 256}, {19, 128}, {20, 128}, {21, 256}, {30, 384}, {39, 256}, {40, 1024}, {43, 128}, {80, 128}, {509, 128}} {
		m, k := shape[0], shape[1]
		src := make([]int8, m*k+3)
		a := src[3:]
		var seed uint32 = 9873
		next := func() uint32 { seed = 1664525*seed + 1013904223; return seed >> 8 }
		for i := range a {
			a[i] = int8(next()%3) - 1
		}
		for _, five := range []bool{false, true} {
			p, err := PackWide(a, m, k, five)
			if err != nil || p.Bytes() != 2*(m/10)*k+(m%10)*k/4 || p.Bytes() != p.BackingBytes() {
				t.Fatal(shape, five, err)
			}
			if m >= 10 {
				want := make([]int8, len(p.core.data))
				encode := packGo
				if five {
					encode = packFiveGo
				}
				if !encode(want, a, m/10*10, k) || !slices.Equal(want, p.core.data) {
					t.Fatal(shape, five, "format")
				}
			}
			for _, n := range []int{4, 6, 8} {
				var work int
				if m >= 10 {
					work = n * k
				}
				if p.WorkLen(n) != work {
					t.Fatal(shape, n, work)
				}
				b := make([]int8, n*k+5)[5:]
				for i := range b {
					b[i] = int8(next())
				}
				b[0], b[len(b)-1] = -128, 127
				want := make([]int32, m*n)
				for i := range m {
					for h := range k {
						for j := range n {
							want[i*n+j] += int32(a[i*k+h]) * int32(b[h*n+j])
						}
					}
				}
				out := make([]int32, m*n+2)
				out[0], out[len(out)-1] = -71, 77
				buf := make([]int8, work+4)
				buf[2], buf[len(buf)-1] = -77, 71
				y, w := out[1:len(out)-1], buf[3:len(buf)-1]
				for i := range y {
					y[i] = 41209
				}
				if err := p.Mul(y, b, n, w); err != nil || !slices.Equal(y, want) || out[0] != -71 || out[len(out)-1] != 77 || buf[2] != -77 || buf[len(buf)-1] != 71 {
					t.Fatal(shape, five, n, err)
				}
				if m >= 10 {
					packed := make([]int8, n*k)
					rightGo(packed, b, k, n)
					if !slices.Equal(w, packed) {
						t.Fatal(shape, n, "right format")
					}
				}
				if got := testing.AllocsPerRun(3, func() {
					if err := p.Mul(y, b, n, w); err != nil {
						panic(err)
					}
				}); got != 0 || !slices.Equal(y, want) {
					t.Fatal(shape, five, n, "repeat", got)
				}
			}
		}
	}
}

func TestWideLimits(t *testing.T) {
	for _, five := range []bool{false, true} {
		for _, sg := range []int8{-1, 1} {
			const m = 10
			k := MaxInner
			a := make([]int8, m*k)
			for i := range a {
				a[i] = sg
			}
			p, err := PackWide(a, m, k, five)
			if err != nil {
				t.Fatal(err)
			}
			clear(a)
			for _, n := range []int{4, 6, 8} {
				b := make([]int8, n*k)
				for i := range b {
					b[i] = -128
				}
				w := make([]int8, p.WorkLen(n))
				dst := make([]int32, m*n)
				if err := p.Mul(dst, b, n, w); err != nil {
					t.Fatal(err)
				}
				for i, v := range dst {
					if int(v) != -128*int(sg)*k {
						t.Fatal(five, sg, n, i, v)
					}
				}
				if p.Mul(dst, b, n, w[:len(w)-1]) != ErrShape || p.Mul(dst[1:], b, n, w) != ErrShape || p.Mul(dst, b[1:], n, w) != ErrShape {
					t.Fatal("short buffers")
				}
			}
		}
		a := make([]int8, 11*128)
		for _, i := range []int{0, 127, 255, 10*128 - 1, len(a) - 1} {
			for _, v := range []int8{-128, -2, 2, 127} {
				a[i] = v
				if _, err := PackWide(a, 11, 128, five); err != ErrTrit {
					t.Fatal(five, i, v, err)
				}
			}
			a[i] = 0
		}
		var p *WidePlan
		if p.Mul(nil, nil, 8, nil) != ErrShape {
			t.Fatal("nil plan")
		}
		p, err := PackWide(a, 11, 128, five)
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range []int{-1, 0, 1, 2, 3, 5, 7, 9, 16} {
			if p.WorkLen(n) != 0 || p.Mul(nil, nil, n, nil) != ErrShape {
				t.Fatal(n)
			}
		}
	}
}
