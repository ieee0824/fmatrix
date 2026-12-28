//go:build !armprobe || (overlapprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

// For a suffix and a fixed covering prefix coefficient, every count
// from lo through hi can occur on a shortest path. See TURNS_RIVAL_BOUND.
type signRange struct{ cost, lo, hi int }

func (s signRange) step(bit, here, next int) signRange {
	if bit != here {
		s.cost++
		s.lo += here
		s.hi += here
	}
	if here != next {
		s.cost++
		s.lo += next
		s.hi += next
	}
	return s
}

func bestSign(a, b signRange) signRange {
	if a.cost < b.cost {
		return a
	}
	if b.cost < a.cost {
		return b
	}
	return signRange{a.cost, min(a.lo, b.lo), max(a.hi, b.hi)}
}

func (s signRange) contains(cost, n int) bool {
	return s.cost == cost && s.lo <= n && n <= s.hi
}

func (v *turnParts) bit(j int) int {
	return int(v.raw[j>>5] >> (j & 31) & 1)
}

// Positive and negative tails occupy F mod 4 or F mod 4 + 4 bytes.
// The first case occurs exactly when n mod 4 <= F mod 4. Avoid the DP
// altogether if the inexpensive greedy pairing already attains that.
func (v *turnParts) tune(out []byte, k int) {
	f, n0 := v.plus+v.minus, v.minus
	if n0&3 <= f&3 {
		return
	}
	var states [129][2]signRange
	states[k][1].cost = k + 1
	for j := k - 1; j >= 0; j-- {
		bit := v.bit(j)
		r := states[j+1]
		for u := range 2 {
			states[j][u] = bestSign(r[0].step(bit, u, 0), r[1].step(bit, u, 1))
		}
	}
	best := bestSign(states[0][0], states[0][1])
	// At most three positions to the next multiple of four in either
	// direction. If neither side works, no better split is possible.
	n := n0
	for delta := 1; delta <= 3; delta++ {
		if x := n0 - delta; x >= best.lo && x&3 <= f&3 {
			n = x
			break
		}
		if x := n0 + delta; x <= best.hi && x&3 <= f&3 {
			n = x
			break
		}
	}
	if n == n0 {
		return
	}
	u := 0
	if !states[0][0].contains(f, n) {
		u = 1
	}
	out[0], out[1] = byte(f-n), byte(n)
	end := [2]int{2 + f - n, 2 + f}
	for j := range k {
		bit := v.bit(j)
		r := states[j+1]
		next := 0
		if !r[0].step(bit, u, 0).contains(f, n) {
			next = 1
		}
		if bit != u {
			end[u]--
			out[end[u]] = byte(j)
			n -= u
			f--
		}
		if u != next {
			end[next]--
			out[end[next]] = byte(altPositive(k, j))
			n -= next
			f--
		}
		u = next
	}
}
