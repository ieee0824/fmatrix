package worddot

import (
	"math/bits"
	"testing"
)

// Independent oracle: form every complete list of sums using a
// recurrence, then propagate the existence of a cover downward.
func canUseThree(lo, hi int) []bool {
	can := make([]bool, 32768)
	for i := lo; i <= hi; i++ {
		for j := i; j <= hi; j++ {
			for k := j; k <= hi; k++ {
				var values [8]int
				for b, c := range [3]int{i, j, k} {
					for t := 0; t < 1<<b; t++ {
						values[(1<<b)+t] = values[t] + c
					}
				}
				s := 0
				for _, v := range values {
					if v >= -8 && v <= 7 && v != 0 {
						s |= 1 << ((v + 15) % 16)
					}
				}
				can[s] = true
			}
		}
	}
	for b := 1; b <= 1<<14; b <<= 1 {
		for s := 32767; s >= 0; s-- {
			if s&b != 0 && can[s] {
				can[s-b] = true
			}
		}
	}
	return can
}

func TestLocalBasis(t *testing.T) {
	table := newCatalog()
	constrained, wide := canUseThree(-8, 7), canUseThree(-15, 15)
	tight, lower, higher := canUseThree(-11, 10), canUseThree(-10, 10), canUseThree(-11, 9)
	var counts [5]int
	var improved int
	for s := uint16(1); s < 32768; s++ {
		var src []int8
		for v := int8(-8); v < 8; v++ {
			if v != 0 && s&(1<<((int(v)+15)%16)) != 0 {
				src = append(src, v)
			}
		}
		if len(src) > 8 {
			continue
		}
		best := 4
		if constrained[s] {
			best = 3
		}
		if len(src) <= 2 {
			best = len(src)
		}
		if len(src) == 3 {
			for _, a := range src {
				for _, b := range src {
					if a == b {
						continue
					}
					for _, c := range src {
						if a != c && b != c && a+b == c {
							best = 2
						}
					}
				}
			}
		}
		code := table.recipe(s)
		if termCount(code) != best {
			t.Fatalf("%x gives %x for %v, want %d", s, code, src, best)
		}
		counts[best]++
		if !constrained[s] && wide[s] {
			improved++
		}
		if wide[s] != tight[s] {
			t.Fatal("wide coefficient", src)
		}
		var out [4]uint16
		emitBasis(out[:best], src, 0x900, code)
		for j, v := range src {
			got := 0
			for _, item := range out[:best] {
				if item&0xf00 != 0x900 || item&0xff == 0 || bits.Len16(item&255) > len(src) {
					t.Fatal("mask", item, src)
				}
				got += int(int16(item)>>12) * int((item>>j)&1)
			}
			if got != int(v) {
				t.Fatal(src, j, out)
			}
		}
	}
	set := func(a ...int8) uint16 {
		var s uint16
		for _, x := range a {
			s |= digitMask(x)
		}
		return s
	}
	if lower[set(-8, -7, 4, 7)] || higher[set(-7, 3, 6, 7)] {
		t.Fatal("endpoints not tight")
	}
	if counts != [5]int{0, 15, 175, 3317, 19311} || improved != 144 {
		t.Fatal(counts, improved)
	}
	t.Log("minimum numbers of table reads", counts, "improved with signed five-bit digits", improved)
}
