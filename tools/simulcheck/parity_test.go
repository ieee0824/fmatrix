package main

import (
	"testing"
)

func TestOddAllLowerDigits(t *testing.T) {
	for w := 0; w <= 256; w++ {
		for x := -w; x <= w; x++ {
			for _, y := range []int{-65277, -257, 0, 257, 65277} {
				c := parityStats{}
				want := uint64(x & 1)
				got := oddDigit(x+oddBase*y, w, []uint64{0xffff, 1 << 63, 3}, []uint64{1, 1 << 63, want}, &c)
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
	p := parityPlan{words: 1, height: 1, weight: []int{128, 1, 128}, rows: []uint64{0, 1}}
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
		p := r.parityPlan()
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
