//go:build armprobe

package cyclic

// Experimental two-floor-sum control. Only the low word is needed
// because their difference, the intersection count, is at most n.
// Use the same two-word division helper as the one-descent kernel.
func floorWord(n, m, a, b uint32) uint32 {
	var total uint32
	for {
		if a >= m {
			q := a / m
			total += uint32((uint64(n)*uint64(n-1))>>1) * q
			a -= q * m
		}
		if b >= m {
			q := b / m
			total += n * q
			b -= q * m
		}
		y := uint64(n)*uint64(a) + uint64(b)
		if y < uint64(m) {
			return total
		}
		n, b = divmod(y, m)
		m, a = a, m
	}
}

func twoSums(n, m, a, b, t uint32) uint32 {
	if a <= 1 || a == m-1 || n <= 1 || t == 0 || t == m {
		return rectangle(n, m, a, b, t)
	}
	sum := floorWord(n, m, a, b)
	if b < t {
		return sum + n - floorWord(n, m, a, b+m-t)
	}
	return sum - floorWord(n, m, a, b-t)
}

// MulTwoSums is an experimental control for Mul with identical layouts.
func (p Plan) MulTwoSums(dst []int64) error { return p.multiply(dst, twoSums) }

// MulRectangles always counts boundary pairs, even when a merge is possible.
func (p RunPlan) MulRectangles(dst []int64) error { return p.multiply(dst, rectangle) }

// MulOriginalZero is the first selector applied with no available
// scratch. Keep it beside MulAuto to measure both on one guest build.
func (p RunPlan) MulOriginalZero(dst []int64) error { return p.multiplyAuto(dst, nil, true) }
