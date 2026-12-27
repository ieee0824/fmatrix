//go:build !armprobe

package indexpanel

import (
	"math/bits"
	"math/rand/v2"
	"os"
	"slices"
	"testing"
)

func TestShelfAll(t *testing.T) {
	rng := rand.New(rand.NewPCG(173, 179))
	full := os.Getenv("FMATRIX_SHELF") == "full"
	for n := 6; n <= 22; n++ {
		for a := 3; 2*a <= n; a++ {
			if !full && colexBinomial(n, a) > 18000 {
				continue
			}
			input := make([]int8, 4*n+1)
			for j := range input {
				input[j] = int8(rng.Uint32())
			}
			copy(input, []int8{-128, 127, -127, 0, 1})
			for _, b := range [][]int8{input[:n*4], input[1:]} {
				y, _ := colexReference(n, a, b)
				raw := make([]int32, len(y)+2)
				for mode := ShelfFull; mode <= Shelf13; mode++ {
					p, err := NewShelf(n, a, mode)
					if err != nil || p.Rows()*4 != len(y) || p.Bytes() < 3 || mode != ShelfFull && p.WorkLen4() > 8192 {
						t.Fatal(n, a, mode)
					}
					var mask uint32
					j, x, r := 0, 0, 0
					for z := 0; z < 1<<(n-p.p); z++ {
						if bits.OnesCount(uint(z)) > a {
							continue
						}
						if uint32(z) != mask || j != bits.OnesCount(uint(z)) || z > 0 && x != bits.TrailingZeros(uint(z)) {
							t.Fatal("mask", n, a, p.p, z, mask, j, x)
						}
						if p.tape != nil && byte(j|x<<4) != p.tape[r] {
							t.Fatal("high tape")
						}
						mask, j, x = shelfNext(mask, j, x, a)
						r++
					}
					if r != p.blocks {
						t.Fatal("high count")
					}
					w := make([]uint32, p.WorkLen4()+2)
					for _, native := range []bool{false, true} {
						for i := range raw {
							raw[i] = 6666
						}
						for i := range w {
							w[i] = 0xabccbbaa
						}
						dst := raw[1 : len(raw)-1]
						if e := p.mul(dst, b, w[1:len(w)-1], native); e != nil {
							t.Fatal(e)
						}
						if w[0] != 0xabccbbaa || w[len(w)-1] != 0xabccbbaa || raw[0] != 6666 || raw[len(raw)-1] != 6666 {
							t.Fatal("overrun")
						}
						if !slices.Equal(y, dst) {
							for i, v := range y {
								if dst[i] != v {
									t.Fatal(n, a, mode, native, i, dst[i], v)
								}
							}
						}
					}
				}
			}
		}
	}
}

func TestShelfValidation(t *testing.T) {
	var zero *ShelfPlan
	if zero.Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil")
	}
	for _, s := range [][2]int{{3, 1}, {6, 4}, {23, 7}, {5, 3}} {
		if _, e := NewShelf(s[0], s[1], ShelfFull); e != ErrShape {
			t.Fatal(s)
		}
	}
	_, masks := colexReference(8, 4, make([]int8, 32))
	a := make([]int8, len(masks)*8)
	for i, v := range masks {
		for j := 0; j < 8; j++ {
			a[8*i+j] = int8(v >> j & 1)
		}
	}
	b := make([]int8, 32)
	y := make([]int32, 280)
	for mode := ShelfFull; mode <= Shelf13; mode++ {
		p, e := PackShelf(a, 70, 8, mode)
		if e != nil {
			t.Fatal(e)
		}
		w := make([]uint32, p.WorkLen4())
		if p.Mul4(y, b, w[1:]) != ErrShape || p.Mul4(y[1:], b, w) != ErrShape || p.Mul4(y, b[1:], w) != ErrShape {
			t.Fatal("length")
		}
		if testing.AllocsPerRun(15, func() { _ = p.Mul4(y, b, w) }) != 0 {
			t.Fatal("allocated")
		}
	}
	a[39] ^= 1
	if _, err := PackShelf(a, 70, 8, Shelf13); err != ErrShape {
		t.Fatal("one wrong bit")
	}
}
