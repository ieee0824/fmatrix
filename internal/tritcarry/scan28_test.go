package tritcarry

import (
	"slices"
	"testing"
)

func TestScan28Codes(t *testing.T) {
	for offset := range 16 {
		var buf [16 + 128]int8
		z := buf[offset : offset+128]
		for p := range z {
			for code := range 256 {
				z[p] = int8(code)
				if scan28OK(z) == low28Exception[code] {
					t.Fatal(offset, p, code)
				}
			}
			z[p] = 0
		}
	}
	for n := 0; n <= 513; n++ {
		z := make([]int8, n)
		if !scan28OK(z) {
			t.Fatal("zeros", n)
		}
		if n == 0 {
			continue
		}
		z[n-1] = -64
		if scan28OK(z) {
			t.Fatal(n)
		}
	}
}

func TestScan28Plan(t *testing.T) {
	for _, m := range []int{1, 9, 10, 19, 20, 70, 80, 89, 90, 130, 159, 240} {
		for _, bad := range []func(int) bool{
			func(i int) bool { return false }, func(i int) bool { return true },
			func(i int) bool { return i%2 == 0 }, func(i int) bool { return i >= 8 },
		} {
			a := linear28Input(m, 128, bad)
			for _, overlap := range []bool{false, true} {
				p, err := PackColumns(a, m, 128, Lookup28, overlap)
				if err != nil {
					t.Fatal(err)
				}
				v, err := p.CheckLinear28()
				if err != nil {
					t.Fatal(err)
				}
				h, err := p.NibbleLinear28()
				if err != nil || h.core != v.core || h.fast != v.fast || !slices.Equal(h.mask, v.mask) || v.Bytes() != h.Bytes() {
					t.Fatal(m, overlap, err)
				}
				w, err := p.ScanLinear28()
				if err != nil || w.core != v.core || w.fast != v.fast || !slices.Equal(w.mask, v.mask) || v.Bytes() != w.Bytes() {
					t.Fatal(m, overlap, err)
				}
			}
		}
	}
	var p *WidePlan
	for _, q := range []*WidePlan{p, {}, {code: Shift28, core: &Plan{k: 128}}} {
		if _, err := q.ScanLinear28(); err != ErrShape {
			t.Fatal(err)
		}
	}
}
