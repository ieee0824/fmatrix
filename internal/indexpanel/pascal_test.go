//go:build !armprobe || (colexprobe && pascalprobe)

package indexpanel

import (
	"math/bits"
	"slices"
	"testing"
)

func TestPascalAll(t *testing.T) {
	shapes, products, rows := 0, 0, 0
	for n := 8; n <= 22; n++ {
		for k := 3; 2*k <= n; k++ {
			m := colexBinomial(n, k)
			if m > 16384 {
				continue
			}
			shapes++
			var masks []uint32
			for x := uint32(1)<<k - 1; x < 1<<n; x = colexNext(x) {
				masks = append(masks, x)
			}
			if len(masks) != m {
				t.Fatal(n, k)
			}
			var saved *PascalPlan
			for mode := Pascal2; mode <= PascalMask8; mode++ {
				p, err := NewPascal(n, k, mode)
				if err != nil || p.Rows() != m {
					t.Fatal(n, k, mode, err)
				}
				if p.words > 921 || p.depth > 7 || p.Bytes() <= 3 {
					t.Fatal("field bound", n, k, mode, p.words, p.depth)
				}
				if mode == Pascal8 {
					saved = p
				}
				if mode == PascalMask8 && (!slices.Equal(p.low, saved.low) || p.words != saved.words || len(p.high) != len(saved.high)) {
					t.Fatal("table control")
				}
				offset := 0
				for j, x := range p.high {
					z := int(x >> 18 & 1023)
					if z == 0 || z > 560 || int(x>>8&1023)+z > p.words {
						t.Fatal("bad span", n, k, x)
					}
					if mode == PascalMask8 && (p.first[j] != masks[offset] || x&0x8fffffff != saved.high[j]&0x8fffffff) {
						t.Fatal("mask control", n, k, j)
					}
					offset += z
				}
				if offset != m {
					t.Fatal("row count")
				}
				for _, shift := range []int{0, 1} {
					b := pickZeroAligned[int8](4*n, shift)
					for j := range n {
						b[4*j], b[4*j+1], b[4*j+2], b[4*j+3] = -128, 127, int8(31*j+3), int8(97*j*j+23)
					}
					want := make([]int32, 4*m)
					for j, x := range masks {
						for ; x != 0; x &= x - 1 {
							col := bits.TrailingZeros32(x)
							for lane := range 4 {
								want[j*4+lane] += int32(b[col*4+lane])
							}
						}
					}
					ctrl := slices.Clone(b)
					w, d := make([]uint32, p.WorkLen4()+2), make([]int32, len(want)+2)
					for j := range w {
						w[j] = 0x38493021
					}
					d[0], d[len(d)-1] = -20000, 20000
					if p.Mul4(d[1:len(d)-1], b, w[1:len(w)-1]) != nil || !slices.Equal(want, d[1:len(d)-1]) || w[0] != 0x38493021 || w[len(w)-1] != 0x38493021 || d[0] != -20000 || d[len(d)-1] != 20000 || !slices.Equal(ctrl, b) {
						t.Fatal("value or bounds", n, k, mode, shift)
					}
					if n == 12 && k == 3 && shift == 0 && testing.AllocsPerRun(20, func() { p.Mul4(d[1:len(d)-1], b, w[1:len(w)-1]) }) != 0 {
						t.Fatal("allocation", mode)
					}
				}
				products++
				rows += m
			}
		}
	}
	if shapes != 51 || products != 255 {
		t.Fatal(shapes, products)
	}
	t.Log("shapes, plans, rows per alignment", shapes, products, rows)
}

func TestPascalInvalid(t *testing.T) {
	for _, s := range [][3]int{{8, 4, 0}, {8, 4, 6}, {7, 3, 2}, {10, 2, 2}, {22, 11, 2}, {18, 10, 2}, {23, 3, 2}} {
		if _, err := NewPascal(s[0], s[1], PascalMode(s[2])); err != ErrShape {
			t.Fatal(s)
		}
	}
	if _, err := PackPascal(make([]int8, 56*8), 56, 8, Pascal2); err != ErrShape {
		t.Fatal("zero")
	}
	if (*PascalPlan)(nil).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil")
	}
	p, _ := NewPascal(8, 3, Pascal16)
	w, d, b := make([]uint32, p.WorkLen4()), make([]int32, 4*p.Rows()), make([]int8, 32)
	if p.Mul4(d, b, w[1:]) != ErrShape || p.MulGo4(d, b[1:], w) != ErrShape || p.Mul4(d[1:], b, w) != ErrShape {
		t.Fatal("short")
	}
}
