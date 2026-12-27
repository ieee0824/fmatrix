//go:build !armprobe

package indexpanel

import (
	"math/bits"
	"slices"
	"testing"
)

func TestLUTLayout(t *testing.T) {
	// Each table is queried with every key, in a different order.
	const m = 259
	a := make([]int8, m*128)
	want := make([]int32, m*4)
	b := make([]int8, 512)
	for i := range m {
		for g := range 16 {
			key := byte((2*g+1)*i + g*29)
			if i >= 256 {
				key = []byte{0, 255, 213}[i-256]
			}
			for j := range 8 {
				a[128*i+8*g+j] = int8(key >> j & 1)
			}
		}
	}
	for mode := LayoutZero; mode <= LayoutSignCode; mode++ {
		plan, err := PackLayout(a, m, 128, mode)
		if err != nil || plan.Bytes() != 16*m || plan.WorkLen4() != 8192 {
			t.Fatal(mode, err)
		}
		if plan.Mul4(want, b, make([]uint32, 8191)) != ErrShape || plan.Mul4(want[1:], b, make([]uint32, 8192)) != ErrShape ||
			plan.Mul4(want, b[1:], make([]uint32, 8192)) != ErrShape {
			t.Fatal("shape")
		}
		for pass := 0; pass < 2; pass++ {
			clear(want)
			for j := range 128 {
				b[4*j], b[4*j+1], b[4*j+2], b[4*j+3] = -128, 127, int8(15*j+pass), int8(-11*j-5*pass)
			}
			for i, bit := range a {
				for lane := range 4 {
					want[4*(i/128)+lane] += int32(bit) * int32(b[4*(i%128)+lane])
				}
			}
			buf := make([]uint32, 8192+3)
			for j := range buf {
				buf[j] = 0xa55ac33c
			}
			out := make([]int32, m*4+2)
			shift := pass + 1
			w := buf[shift : shift+8192 : shift+8192]
			if err := plan.Mul4(out[1:len(out)-1], b, w); err != nil || !slices.Equal(want, out[1:len(out)-1]) {
				t.Fatal("rows", mode, pass, err)
			}
			if out[0] != 0 || out[len(out)-1] != 0 || buf[shift-1] != 0xa55ac33c || buf[shift+8192] != 0xa55ac33c {
				t.Fatal("sentinel")
			}
			for g := range 16 {
				for key := range 256 {
					var val quad
					for j := range 8 {
						if key>>j&1 != 0 {
							for lane := range 4 {
								val[lane] += int64(b[32*g+4*j+lane])
							}
						}
					}
					p := key ^ int(lineColors[plan.color][g>>1])<<2
					if roundEntry(w, 256*g+p) != val.lanes() {
						t.Fatal("table", mode, g, key)
					}
				}
			}
		}
	}
	a[123] = -1
	for _, args := range [][3]int{{m, 128, 0}, {m, 127, 0}, {m, 128, 7}, {0, 128, 0}, {-1, 128, 0}} {
		if _, err := PackLayout(a, args[0], args[1], LUTLayout(args[2])); err != ErrShape {
			t.Fatal("invalid", args)
		}
	}
	var p *LayoutPlan
	if p.Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil")
	}
}

func TestLUTLayoutSets(t *testing.T) {
	for _, layout := range []LUTLayout{LayoutCode, LayoutReverse} {
		for g, c := range lineColors[layout] {
			for j := 0; j < g; j++ {
				if bits.OnesCount8(lineColors[layout][j]^c) < 3 {
					t.Fatal(layout, g, j)
				}
			}
		}
		for start := range 128 {
			var seen [128]bool
			for g := range 16 {
				for _, row := range []int{0, 1, 2, 4, 8, 16, 32} {
					line := row ^ int(lineColors[layout][g>>1])
					set := (start + 64*g + line) % 128
					if seen[set] {
						t.Fatal(layout, start, g, line, set)
					}
					seen[set] = true
				}
			}
		}
	}
}
