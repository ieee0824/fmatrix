package main

import "testing"

// In the fixed-parameter lower-bound example, the only crowded
// subset is empty. Sum over T, without the shortened formula for Z.
func TestFixedSuffixPrices(t *testing.T) {
	p := paper(16, 14)
	if p.K != 65536 || p.L != 9 || p.N*p.N != 256 {
		t.Fatal(p)
	}
	var costs [15][15]int64
	for _, s := range []int{12, 14} {
		for r := 0; r <= s; r++ {
			early := (1 << r) - 1
			late := (1 << s) - 1 - early
			var z int64
			for u := 0; u < 1<<s; u++ {
				if u&late == 0 {
					z += p.K
				}
				if u&early == 0 && u != 0 {
					z += p.L
				}
			}
			if z != p.K*(1<<r)+p.L*((1<<(s-r))-1) {
				t.Fatal(s, r, z)
			}
			costs[s][r] = z
		}
	}
	var checks int
	for first := 0; first < 1<<14; first++ {
		r := pop(first & 4095)
		j := pop(first >> 12)
		got := costs[12][r] + costs[14][r+j]
		want := int64(315374 - 8192*j)
		if j == 2 {
			want += 102400
		}
		if r == 0 {
			if got != want {
				t.Fatal(first, got, want)
			}
		} else if diff := got - costs[12][r-1] - costs[14][r+j-1]; diff < 38912 {
			t.Fatal(first, diff)
		}
		checks++
	}
	t.Log("local assignments", checks)
}
