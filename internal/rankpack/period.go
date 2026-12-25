package rankpack

// RatioLimit is a proved upper bound on R/C for every input. No division
// is needed when C=0 because then R=0. The returned bound need not be
// attained. The test takes O(k) time and constant space.
func RatioLimit(limits []uint32) uint64 {
	if _, ok := FirstGap(limits); !ok {
		return 1
	}
	k := uint64(len(limits)) + 1
	b := uint64(limits[len(limits)-1]) + 1
	bound := k
	// One free group's first j+1 points must fit in the accepted block
	// containing its first point or the d_j positions to its right.
	// Compute minimum short-interval holes per unit of capacity too.
	var p, q uint64
	for i, d := range limits {
		j, length := uint64(i+1), uint64(d)+1
		bound = min(bound, (k+uint64(d))/(j+1))
		if length < b && (q == 0 || (length-j)*q < p*j) {
			p, q = length-j, j
		}
	}
	// For t new levels at one block: t*k+1+(p/q)*((t-1)*k+1) <= b.
	// The first-gap condition gives p/q <= e <= b-1-k. All products
	// fit in 64 bits since k < b <= 2^32 and p+q < b.
	return min(bound, 2+((b-1-k)*q-p)/((p+q)*k))
}

// ConsecutiveGapPeriods includes the residue certificate and a second,
// potentially shorter period built with an evenly spaced tail. A true
// result certifies the exact maximum R-C and R<=2*C. See RANK_PERIOD.md.
func ConsecutiveGapPeriods(limits []uint32, width uint32) (uint64, bool) {
	if g, ok := ConsecutiveGapResidues(limits, width); ok {
		return g, true
	}
	w, _ := FirstGap(limits)
	k := uint64(len(limits)) + 1
	a := w.Skip + 1
	b := uint64(limits[len(limits)-1]) + 1
	if RatioLimit(limits) != 2 || uint64(limits[0])+1 != a {
		return 0, false
	}
	for i, d := range limits {
		if length := uint64(d) + 1; length < b && length < uint64(i+1)*a {
			return 0, false
		}
	}
	if b < max((k-1)*a+2, (k-2)*a+k+1) {
		return 0, false
	}
	if uint64(width) < w.Width {
		return 0, true
	}
	return 1 + (uint64(width)-w.Width)/(k*(a+1)), true
}
