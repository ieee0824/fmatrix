package main

import "testing"

// The bit tests of two ternary features, each repeated three times.
// Keep one test from each nonconstant-center class. Its rational
// weight, in fortieths, is just above or below the multiplicity.
// Unselected tests with constant centers supply a nonzero PCP offset.
type jointBit struct {
	rows, centers int
	numerator     int
}

func jointSketchBits() []jointBit {
	rows := [][2]int{{0, 0}, {1, 1}, {1, 0}, {0, 1}, {2, 0}}
	centers := [][2]int{{0, 0}, {1, 1}, {1, 1}}
	var selected []jointBit
	for j := range 2 {
		for v := range 3 {
			b := jointBit{}
			for i, x := range rows {
				if x[j] == v {
					b.rows |= 1 << i
				}
			}
			for g, x := range centers {
				if x[j] == v {
					b.centers |= 1 << g
				}
			}
			if b.centers != 0 && b.centers != 7 {
				b.numerator = 119 + 2*j
			}
			selected = append(selected, b)
		}
	}
	return selected
}

// Minimum over assignments to three named centers. Empty labels are
// allowed only for the first answer. State records which labels occur.
func jointSketchAssign(b []jointBit) (int64, int64) {
	const inf int64 = 1 << 40
	dp := [8]int64{0, inf, inf, inf, inf, inf, inf, inf}
	for i := range 5 {
		var tmp [8]int64
		for j := range tmp {
			tmp[j] = inf
		}
		for g := range 3 {
			var loss int64
			for _, f := range b {
				if (f.rows>>i^f.centers>>g)&1 != 0 {
					loss += int64(f.numerator / 2) // twentieths, rounded down
				}
			}
			for mask, value := range dp {
				dst := mask | 1<<g
				tmp[dst] = min(tmp[dst], value+loss)
			}
		}
		dp = tmp
	}
	best := inf
	for _, x := range dp {
		best = min(best, x)
	}
	return best, dp[7]
}

// Check the transformation used in the proof, not a numerical SVD or
// a BSS implementation. R^2=100, m=5. Every projection denominator
// divides den. Intermediate products fit in int64, including on ARM.
func TestJointProjectionAndRounding(t *testing.T) {
	const den int64 = 100 * 101 * 102 * 103 * 104 * 105
	const offset int64 = 3 // Three copies of (first feature == 2).
	bits := jointSketchBits()
	free, exact := jointSketchAssign(bits)
	best := [2]int64{1 << 40, 1 << 40}
	real := best
	worstTie := [2]int64{}
	var seen [2]int
	for word := range 243 {
		var labels [5]int
		used, rest := 0, word
		for i := range labels {
			labels[i] = rest % 3
			rest /= 3
			used |= 1 << labels[i]
		}
		var v, q, reducedV, reducedQ, rounded int64
		for _, b := range bits {
			var loss, projection int64
			for g := range 3 {
				c := int64(b.centers >> g & 1)
				var size, ones, miss int64
				for i, h := range labels {
					if g != h {
						continue
					}
					x := int64(b.rows >> i & 1)
					ones += x
					size++
					miss += (x - c) * (x - c)
				}
				// Direct squared error at fitted scalar p/d. Each
				// response has weight 1, the pinned row weight 100.
				d, p := 100+size, 100*c+ones
				numer := ones*(d-p)*(d-p) + (size-ones)*p*p + 100*(d*c-p)*(d*c-p)
				sum := ones - c*size
				if numer != miss*d*d-sum*sum*d || numer%d != 0 || den%d != 0 {
					t.Fatal("projection identity", word, b, g)
				}
				projection += (numer / d) * (den / d)
				loss += miss
			}
			if 21*projection < 20*loss*den || projection > loss*den {
				t.Fatal("pinning bounds", word, b)
			}
			v += 3 * loss
			q += 3 * projection
			reducedV += int64(b.numerator) * loss
			reducedQ += int64(b.numerator) * projection
			rounded += int64(b.numerator/2) * loss
		}
		// Q and reducedQ are in units 1/den and 1/(40*den);
		// reducedV and rounded have units 1/40 and 1/20.
		value := reducedQ + 40*offset*den
		if value < 38*q || value > 42*q {
			t.Fatal("PCP with additive constant", word, q, value)
		}
		if 2*rounded > reducedV || reducedV-2*rounded > 2*v {
			t.Fatal("integer rounding", word, v, rounded, reducedV)
		}
		if rounded+20*offset < 17*v || rounded+20*offset > 23*v {
			t.Fatal("simultaneous bound", word, v, rounded)
		}
		for e := range 2 {
			if e == 1 && used != 7 {
				continue
			}
			seen[e]++
			real[e] = min(real[e], v)
			if rounded < best[e] {
				best[e], worstTie[e] = rounded, v
			} else if rounded == best[e] {
				worstTie[e] = max(worstTie[e], v)
			}
		}
	}
	if best != [2]int64{free, exact} || seen != [2]int{243, 150} {
		t.Fatal("assignment DP", best, free, exact, seen)
	}
	for i := range best {
		if 2*worstTie[i] > 3*real[i] {
			t.Fatal("relative loss at epsilon=1/2", i, real, worstTie)
		}
	}
}

// For A=I, every signed predicate, up to complement, marks one
// or two rows. Check the exact minimum for distinct response words.
// Each still-confusable pair is a bit. A predicate can only delete
// currently confusable pairs, so branch on how many tests remain.
func TestJointIdentitySeparation(t *testing.T) {
	for g := 2; g <= 7; g++ {
		for _, star := range []bool{false, true} {
			var cuts []uint32
			for _, e := range jointEdges(g, false) {
				if star && e.u != 0 {
					continue
				}
				var cut uint32
				for i := 1; i <= g; i++ {
					for j := 1; j < i; j++ {
						if (i == e.u || i == e.v) != (j == e.u || j == e.v) {
							cut |= uint32(1) << ((i-1)*(i-2)/2 + j - 1)
						}
					}
				}
				cuts = append(cuts, cut)
			}
			var can func(uint32, int, int) bool
			can = func(pairs uint32, start, left int) bool {
				if pairs == 0 {
					return true
				}
				if left == 0 {
					return false
				}
				for i := start; i < len(cuts); i++ {
					if pairs&cuts[i] != 0 && can(pairs&^cuts[i], i+1, left-1) {
						return true
					}
				}
				return false
			}
			want := (2*(g-1) + 2) / 3
			if star {
				want = g - 1
			}
			all := uint32(1)<<(g*(g-1)/2) - 1
			if can(all, 0, want-1) || !can(all, 0, want) {
				t.Fatal("identity separation", g, star, want)
			}
		}
	}
}
