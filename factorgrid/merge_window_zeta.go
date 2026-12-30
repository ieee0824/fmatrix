package factorgrid

import "math/bits"

// A closing event contributes -1 iff every pending consumer was
// touched. Expand the conjunction by inclusion-exclusion. The pending
// reach sets are disjoint, so one Gray-code bit flip toggles an
// entire consumer by XOR, even after clipping to the window.
func windowClose(hist []int32, need []uint32) {
	hist[0]--
	sign := int32(1)
	union := uint32(0)
	for j := 1; j < 1<<len(need); j++ {
		union ^= need[bits.TrailingZeros(uint(j))]
		hist[int(union)&(len(hist)-1)] += sign
		sign = -sign
	}
}

// Sum terms whose mask is contained in the unvisited complement.
func windowZeta(hist []int32, masks []uint32, dst []int32) {
	for bit := 1; bit < len(hist); bit <<= 1 {
		for i := 0; i < len(hist); i += 2 * bit {
			for j := i; j < i+bit; j++ {
				hist[j+bit] += hist[j]
			}
		}
	}
	for j, m := range masks {
		dst[j] = hist[(len(hist)-1)^int(m)]
	}
}

// Transform only when scanning each consumer separately for every
// state would exceed the dense transform cost. Both paths are exact.
func (e *windowEvents) transform(k, d, count int) bool {
	n := 0
	for j := max(0, k-d); j < min(k+d, len(e.buckets)-1); j++ {
		n += e.buckets[j].jobs
	}
	return uint64(n)*uint64(count) > uint64(d+1)<<(2*d)
}
