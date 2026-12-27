//go:build !armprobe || (paintprobe && zerofastprobe && rows23probe && streams23probe)

package indexpanel

import (
	"slices"
	"testing"
)

func TestStream23Products(t *testing.T) {
	// Exercise every occupancy mask, every incomplete block length,
	// the 0/127 columns, signed extrema and an unaligned B fallback.
	const rows = 8 * 256
	a := make([]int8, rows*128)
	for i := range rows {
		x := i * 71 % 128
		r := a[128*i : 128*(i+1)]
		r[x], r[(x+127)%128] = 1, 1
		if i/8&(1<<(i%8)) != 0 {
			r[(x+63)%128] = 1
		}
	}
	for _, m := range []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 16, 17, 18, 19, 20, 21, 22, 23, rows - 1, rows} {
		var flag []byte
		ref, err := PackRows23(a[:m*128], m, 128, Rows23Split)
		if err != nil {
			t.Fatal(err)
		}
		for mode := Stream23Flag; mode <= Stream23GoFold8; mode++ {
			p, err := PackStream23(a[:m*128], m, 128, mode)
			if err != nil || p.Bytes() != cap(p.code) || p.WorkLen4() != 0 {
				t.Fatal(m, mode, err)
			}
			if mode <= Stream23Byte && p.Bytes() != ref.Bytes() {
				t.Fatal("stream length", m, mode)
			}
			if mode == Stream23Flag {
				flag = p.code
			}
			if mode == Stream23Branch && !slices.Equal(p.code, flag) || mode == Stream23Byte && !slices.Equal(p.code, ref.code) {
				t.Fatal("paired bytes", m, mode)
			}
			left := slices.Clone(p.code)
			for _, shift := range []int{0, 1, 2, 3} {
				b := pickZeroAligned[int8](512, shift)
				for j := range 128 {
					b[4*j], b[4*j+1], b[4*j+2], b[4*j+3] = -128, 127, int8(37*j), int8(21-15*j)
				}
				orig := slices.Clone(b)
				d := make([]int32, 4*m+2)
				d[0], d[4*m+1] = -4321, 3214
				want := slices.Clone(d)
				for j, v := range a[:m*128] {
					if v != 0 {
						for l := range 4 {
							want[1+4*(j/128)+l] += int32(b[4*(j%128)+l])
						}
					}
				}
				if p.Mul4(d[1:1+4*m], b, nil) != nil || !slices.Equal(want, d) || !slices.Equal(orig, b) || !slices.Equal(left, p.code) {
					t.Fatal("product or guards", m, mode, shift)
				}
				if m == 19 && shift == 0 && testing.AllocsPerRun(10, func() { p.Mul4(d[1:1+4*m], b, nil) }) != 0 {
					t.Fatal("product allocation", mode)
				}
			}
		}
	}
}

func TestStream23Shapes(t *testing.T) {
	for mode := Stream23Flag; mode <= Stream23GoFold8; mode++ {
		a := make([]int8, 128*11)
		for j := range 11 {
			a[128*j], a[128*j+1], a[128*j+2] = 1, 1, 1
		}
		for _, i := range []int{0, 7, 10} {
			for _, r := range [][4]int8{{}, {0, 1, 0, 0}, {1, 1, 1, 1}, {1, -1, 1, 0}} {
				b := slices.Clone(a)
				copy(b[128*i:], r[:])
				if _, err := PackStream23(b, 11, 128, mode); err != ErrShape {
					t.Fatal(mode, i, r)
				}
			}
		}
		p, err := PackStream23(a, 11, 128, mode)
		if err != nil {
			t.Fatal(err)
		}
		d, b := make([]int32, 44), make([]int8, 512)
		if p.Mul4(d, b[:511], nil) != ErrShape || p.Mul4(d[1:], b, nil) != ErrShape {
			t.Fatal("product shape", mode)
		}
	}
	if _, err := PackStream23(make([]int8, 128), 1, 128, Stream23GoFold8+1); err != ErrShape {
		t.Fatal("mode")
	}
	if (*Stream23Plan)(nil).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil plan")
	}
}
