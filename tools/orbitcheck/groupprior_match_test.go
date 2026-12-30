package main

import (
	"math/bits"
	"testing"
)

// Alphabet 0,1,2. Symbol 0 has no opening charge. As all three are
// distinct, this also tests the alphabet 0,1,-1.
func priorPartial(row, fixed []int, cap, fee int, unlimited bool) int {
	s := len(fixed)
	var freq [5][3]int
	var outside [3]int
	slots := 0
	for i, v := range row {
		if i < s {
			b := fixed[i]
			freq[b][v]++
			if b+1 > slots {
				slots = b + 1
			}
		} else {
			outside[v]++
		}
	}
	if !unlimited {
		slots = cap
	}
	base := len(row)
	if unlimited {
		base = s
		for _, f := range outside[1:] {
			if f > 0 {
				base++
			}
		}
	}
	// Partial matching over slots and symbols. The empty matching is legal.
	var dp [8]int
	for b := 0; b < slots; b++ {
		score := freq[b]
		score[1] -= fee
		score[2] -= fee
		best := score[0]
		for _, v := range score[1:] {
			if v > best {
				best = v
			}
		}
		base -= best
		next := dp
		for mask := range dp {
			free := 7 ^ mask
			for free != 0 {
				t := bits.TrailingZeros(uint(free))
				free &= free - 1
				gain := outside[t] + score[t] - best
				if unlimited {
					gain = 0
					if t != 0 && outside[t] > 0 && score[t] == best {
						gain = 1
					}
				}
				k := mask | (1 << t)
				if v := dp[mask] + gain; v > next[k] {
					next[k] = v
				}
			}
		}
		dp = next
	}
	return base - dp[7]
}

// Independent reference: enumerate assignments to nonempty groups;
// for each group try each possible constant directly.
func priorExtend(row, fixed []int, cap, fee int) int {
	best := len(row)
	priorParts(len(row), cap, func(id []int, k int) {
		for i, x := range fixed {
			if id[i] != x {
				return
			}
		}
		total := 0
		for b := 0; b < k; b++ {
			part := len(row)
			for x := 0; x < 3; x++ {
				v := 0
				if x != 0 {
					v += fee
				}
				for i, z := range row {
					if id[i] == b && z != x {
						v++
					}
				}
				part = priorMin(part, v)
			}
			total += part
		}
		best = priorMin(best, total)
	})
	return best
}

func TestGroupPriorPartial(t *testing.T) {
	unlimited, capped := 0, 0
	for m, limit := 1, 3; m <= 5; m, limit = m+1, limit*3 {
		for code := 0; code < limit; code++ {
			row := make([]int, m)
			v := code
			for i := range row {
				row[i] = v % 3
				v /= 3
			}
			for s := 0; s <= m; s++ {
				priorParts(s, m, func(id []int, k int) {
					want := priorExtend(row, id, m, 1)
					if got := priorPartial(row, id, m, 1, true); got != want {
						t.Fatalf("row=%v fixed=%v got=%d want=%d", row, id, got, want)
					}
					unlimited++
					for c := 1; c <= m && c <= 3 && s < m; c++ {
						if k > c {
							continue
						}
						for f := 0; f <= 1; f++ {
							want = priorExtend(row, id, c, f)
							if got := priorPartial(row, id, c, f, false); got != want {
								t.Fatalf("row=%v fixed=%v c=%d fee=%d got=%d want=%d", row, id, c, f, got, want)
							}
							capped++
						}
					}
				})
			}
		}
	}
	if unlimited != 20697 || capped != 25458 {
		t.Fatal(unlimited, capped)
	}
}
