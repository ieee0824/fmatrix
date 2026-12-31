package main

import "testing"

// This search is over one certificate, not over all possible encodings.
// With positive shifts a<=b, the low byte must be independently readable
// and every partial dot must remain in the exact FP integer interval.
func certifiedLength(a, b int, repair bool) int64 {
	low, mid := int64(1)<<a, int64(1)<<b
	limit := mid/2 - 1
	if repair {
		limit = 3*(mid/4) - 1
	}
	return min(low/2-1, limit/(1+mid/low), int64(1<<24)/((low+1)*(mid+1)))
}

func TestPowerLayouts(t *testing.T) {
	for _, fix := range []bool{false, true} {
		best := int64(-1)
		var winners [][2]int
		for a := 1; a < 24; a++ {
			for b := max(2, a); b < 24; b++ {
				k := certifiedLength(a, b, fix)
				if k > best {
					best = k
					winners = nil
				}
				if k == best {
					winners = append(winners, [2]int{a, b})
				}
			}
		}
		want := int64(85)
		if fix {
			want = 127
		}
		if best != want || len(winners) != 1 || winners[0] != [2]int{8, 9} {
			t.Fatal(fix, best, winners)
		}
		t.Logf("repair=%v best K=%d shifts=%v", fix, best, winners)
	}
	for _, c := range [][4]int{{7, 9, 51, 63}, {8, 8, 63, 95}, {8, 9, 85, 127}, {8, 10, 63, 63}, {9, 9, 63, 63}} {
		if int(certifiedLength(c[0], c[1], false)) != c[2] || int(certifiedLength(c[0], c[1], true)) != c[3] {
			t.Fatal(c)
		}
	}
}

// Check the residue argument for every bit split that can admit
// a nonempty direct or repair-certified dot, using both low extremes.
func TestPowerAlarm(t *testing.T) {
	for a := 1; a < 24; a++ {
		for b := max(2, a); b < 24; b++ {
			if certifiedLength(a, b, true) == 0 {
				continue
			}
			p, q := int64(1)<<a, int64(1)<<b
			for mid := 1 - 3*q/4; mid < 3*q/4; mid++ {
				for _, low := range []int64{1 - p/2, 0, p/2 - 1} {
					const high int64 = -1
					z := low + p*mid + p*q*high
					w := z + p/2
					lo := (w & (p - 1)) - p/2
					hi := (w + p*q/2) >> (a + b)
					flag := (w+p*q/4)&(p*q/2) != 0
					if lo != low || (hi != high && !flag) || (-q/2 < mid && mid < q/2 && hi != high) {
						t.Fatal(a, b, low, mid, lo, hi, flag)
					}
				}
			}
		}
	}
}
