package rowsum

// maxWindow caps EACH materialized exact search, not the whole
// planner. The public budget can still pay for arbitrarily many
// independent components. A step is an abstract unit, not a byte.
const maxWindow int64 = 1 << 20

// The masks of one row plus the splits of its nonsingleton subsets
// cost 2^d + sum_{k>=2} C(d,k)(2^(k-1)-1) = (3^d+1)/2.
// Even if some nodes have already been visited they had to be
// charged within this search. Compare with the initial allowance.
func fitsSplits(d int, initial int64) bool {
	if d < 2 {
		return true
	}
	if d > 40 {
		return false
	} // (3^41+1)/2 does not fit int64.
	need := uint64(1)
	for range d {
		need = 3*need - 1
	}
	return need <= uint64(initial)
}

// A real intersection of d terms has two or more users. Every
// subset of size >= floor(Shared/Add)+2 will survive the price
// filter, so simultaneous membership in this one row is unavoidable.
// Saturate the binomial count at machine width. A single isolated
// row does not give this bound.
func fitsMeeting(d int, p Prices, left int64) bool {
	if d < 2 {
		return true
	}
	if d >= 63 {
		return false
	}
	small := p.cap()
	if uint32(d) < small {
		return true
	}
	var w uint64
	choose := uint64(1)
	for j := 0; j <= d-int(small); j++ {
		w += choose
		if w >= 61 || uint64(left)/5 < uint64(1)<<w {
			return false
		}
		// Reaching this point implies choose < 61.
		choose = choose * uint64(d-j) / uint64(j+1)
	}
	return true
}
