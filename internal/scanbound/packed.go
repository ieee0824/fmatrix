package scanbound

// PackedWorst returns the sharp ratio of endpoint-only to unrestricted
// minimum scan lengths, in lowest terms. A row holds at most degree distinct
// references (0..65535). Different references may have the same incidence
// across rows. This need not be sharp after merging identical incidences.
//
// Count one word per row, two per interval, one per initial reference and
// one per change. An edge needs two extra words if either change count
// exceeds 255 or both equal 255. An interior start costs surcharge additional
// words (nonnegative). Both optimizations may choose all interval boundaries.
func PackedWorst(degree, surcharge int) (num, den int64) {
	if degree < 0 || degree > 65535 || surcharge < 0 {
		panic("scanbound: invalid degree or surcharge")
	}

	// If the interior row has degree d, moving to an end costs at most
	// degree-d. Splitting next to the root costs at most 2+d. Their minimum
	// is at most limit. No saving is possible when surcharge >= limit.
	limit := min(degree, (degree+2)/2)
	num, den = 1, 1
	for _, p := range [...]int{255, 510, 765, limit} {
		if p > limit || p <= surcharge {
			continue
		}
		// Achieving premium p before surcharge needs p changes on each
		// arm. Each arm needs ceil(p/255) row words without extensions.
		// An extension costs two extra words and needs at least two
		// edges unless it touches the root. In that case splitting there
		// forces the root cost to be at least p+2, covering both arms'
		// missing row words. Between jumps the ratio increases with p.
		arm := min((p+254)/255, 4)
		base := max(2, p) + 2*p + 1 + 2*arm
		n, d := int64(base+p), int64(base+surcharge)
		if n*den > num*d {
			num, den = n, d
		}
	}
	a, b := num, den
	for b != 0 {
		a, b = b, a%b
	}
	return num / a, den / a
}
