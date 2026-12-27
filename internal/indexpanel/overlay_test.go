//go:build !armprobe

package indexpanel

import (
	"math/bits"
	"math/rand/v2"
	"os"
	"slices"
	"testing"
)

// Count masks directly. Check each active contiguous layer and every
// physical address, including entries read in both directions.
func TestOverlayFootprint(t *testing.T) {
	for n := 6; n <= 22; n++ {
		for a := 3; 2*a <= n; a++ {
			for width := 8; width <= 14; width++ {
				p, e := NewOverlay(n, a, width)
				if e != nil {
					t.Fatal(e)
				}
				z := p.p - 1
				counts := [15]int{}
				for i := 0; i < 1<<z; i++ {
					counts[bits.OnesCount(uint(i))]++
				}
				r := min(a, p.p/2)
				s := max(1, a+p.p-n)
				slots := 0
				for i := r; i >= s-1; i-- {
					if int(p.starts[i]) != slots {
						t.Fatal("gap", n, a, width, i, slots, p.starts)
					}
					slots += counts[i]
				}
				if slots != p.slots || slots > 5812 || p.WorkLen4() != 2*(slots+1+min(a, n-p.p)) {
					t.Fatal("size", n, a, width, slots, p.slots)
				}
				// Both temporary and final levels use disjoint source
				// and destination intervals at every step.
				for i := 1; i <= r; i++ {
					start, prev := int(p.starts[i]), int(p.starts[i-1])
					if start+counts[i] > slots || start < prev+counts[i-1] && prev < start+counts[i] {
						t.Fatal("overlap while building", n, a, width, i, p.starts)
					}
				}
				used := make([]bool, slots)
				for j, op := range p.high {
					if a-j > p.p {
						if op != 0 {
							t.Fatal("phantom block")
						}
						continue
					}
					start, l := int(op&8191), int(op>>13&4095)
					if l != colexBinomial(p.p, a-j) || start+l > slots {
						t.Fatal("range", n, a, width, j, start, l)
					}
					for i := range l {
						used[start+i] = true
					}
				}
				if slices.Contains(used, false) {
					t.Fatal("unused slot", n, a, width)
				}
			}
		}
	}
	for width, want := range map[int]int{10: 382, 11: 638, 12: 1486, 13: 2509, 14: 5798} {
		p, _ := NewOverlay(22, 11, width)
		if p.slots != want {
			t.Fatal(width, p.slots, want)
		}
	}
}

func TestOverlayAll(t *testing.T) {
	rng := rand.New(rand.NewPCG(317, 337))
	full := os.Getenv("FMATRIX_OVERLAY") == "full"
	for n := 6; n <= 22; n++ {
		for a := 3; 2*a <= n; a++ {
			if !full && colexBinomial(n, a) > 18000 {
				continue
			}
			input := make([]int8, 4*n+1)
			for j := range input {
				input[j] = int8(rng.Uint32())
				if j%4 == 0 {
					input[j] = 127
				}
				if j%4 == 1 {
					input[j] = -128
				}
				if j%4 == 2 {
					input[j] = int8(255*(j>>2&1) - 128)
				}
			}
			for _, b := range [][]int8{input[:n*4], input[1:]} {
				y, _ := colexReference(n, a, b)
				raw := make([]int32, len(y)+2)
				for width := 8; width <= 14; width++ {
					p, e := NewOverlay(n, a, width)
					if e != nil || p.Rows()*4 != len(y) {
						t.Fatal(n, a, width, e)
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
							t.Fatal("overrun", n, a, width, native)
						}
						for i, v := range y {
							if dst[i] != v {
								t.Fatal(n, a, width, native, i, dst[i], v)
							}
						}
					}
				}
			}
		}
	}
}

func TestOverlayValidation(t *testing.T) {
	for _, width := range []int{0, 7, 15, 128} {
		if _, e := NewOverlay(12, 4, width); e != ErrShape {
			t.Fatal(width)
		}
	}
	var zero *OverlayPlan
	if zero.Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil")
	}
	for _, s := range [][2]int{{3, 1}, {6, 4}, {23, 7}, {5, 3}} {
		if _, e := NewOverlay(s[0], s[1], 8); e != ErrShape {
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
	for mode := 8; mode <= 14; mode++ {
		p, e := PackOverlay(a, 70, 8, mode)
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
	if _, err := PackOverlay(a, 70, 8, 14); err != ErrShape {
		t.Fatal("one wrong bit")
	}
}
