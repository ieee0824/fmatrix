package main

import "testing"

func TestOddAllLowerDigits(t *testing.T) {
	for w := 0; w <= 256; w++ {
		for x := -w; x <= w; x++ {
			for _, y := range []int{-65277, -257, 0, 257, 65277} {
				c := parityStats{}
				want := uint64(x & 1)
				got := oddDigit(x+oddBase*y, w, oddBase, []uint64{0xffff, 1 << 63, 3}, []uint64{1, 1 << 63, want}, &c)
				if got != x || (c.queries != 0) != (oddAbs(x)+w >= oddBase) {
					t.Fatal(w, x, y, got, c)
				}
			}
		}
	}
}

func TestOddResidueCorrection(t *testing.T) {
	// Force a wrong first quotient at a half-integer boundary.
	// A separately rounded multiply/add can give 32896 here.
	const z = 8454401
	p := parityPlan{words: 1, height: 1, weight: []int{128, 1, 128}, rows: []uint64{0, 1}, radix: []oddRadix{fixedOdd}}
	p.cols[0] = []uint64{1}
	lo, mid, hi := []float32{z - 257*32896}, []float32{32896 - 257*128}, []float32{128}
	var c parityStats
	p.repairRow(lo, mid, hi, 0, 0, &c)
	if lo[0] != -128 || mid[0] != 1 || hi[0] != 128 || c.suspect != 1 || c.queries != 0 {
		t.Fatal(lo, mid, hi, c)
	}
}

func TestOddPlanShape(t *testing.T) {
	if len(parityCases()) != 18 {
		t.Fatal("case count")
	}
	for _, m := range []int{1, 2, 3, 4, 5, 6, 11} {
		r := drawRows(rectCase{"odd", m, 257, 5, 6})
		for i := range r.a {
			r.a[i] = 1
		}
		p := r.parityPlan(false)
		if p.split != p.height {
			t.Fatal(m, p.split)
		}
		for i := range p.height {
			want := float32(1)
			if i+p.height < m {
				want += 4096
			}
			if p.left[i*r.k] != want {
				t.Fatal(m, i, p.left[i*r.k])
			}
		}
	}
}

func TestOddWidest(t *testing.T) {
	// Independently exhaust all odd bases in the admissible box, including
	// rows around the limits where only a few combinations remain.
	for _, x := range []int{0, 128, 159, 214, 255, 256, 257, 310, 510, 511, 2047} {
		for _, y := range []int{0, 133, 192, 200, 254, 256, 257, 510, 511} {
			for _, z := range []int{0, 1, 154, 213, 232, 252, 253, 254, 256, 512, 1024, 2047} {
				best := 0
				for b := 129; b <= 511; b += 2 {
					for c := 129; c <= 511; c += 2 {
						if x+b*y+b*c*z <= (1<<24)-512 {
							best = max(best, min(b-x, c-y))
						}
					}
				}
				got := widestOdd(x, y, z)
				if best == 0 && got == (oddRadix{}) {
					continue
				}
				b, c := got.low, got.middle
				if best <= 0 || b%2 != 1 || c%2 != 1 || min(b, c) < 129 || max(b, c) > 511 ||
					x+b*y+b*c*z > (1<<24)-512 || min(b-x, c-y) != best {
					t.Fatal(x, y, z, b, c, best)
				}
			}
		}
	}
}
