package main

// The compact result has m rows, l columns and limit words for the
// whole computation. Each product of depth p needs (m+l)*p more
// words when it updates the entire compact result at once.
type waveBoard struct{ m, l, limit int }

func (v waveBoard) depth() int {
	if v.m <= 0 || v.l <= 0 || v.m > 1<<15 || v.l > 1<<15 || v.limit <= v.m*v.l || v.limit > 1<<30 {
		return 0
	}
	return (v.limit - v.m*v.l) / (v.m + v.l)
}

// This sufficient condition permits splitting any or all three axes,
// changing the order, and borrowing as yet untouched output cells.
// Failure to certify says nothing about the actual minimum.
func (v waveBoard) optimal() bool {
	p := int64(v.depth())
	if p < 1 {
		return false
	}
	m, l, f := int64(max(v.m, v.l)), int64(min(v.m, v.l)), int64(v.limit)
	s := f - m*l
	return s*2 >= f && f <= 8*l*l && p*(2*m+l) >= f && p*(2*l*s+m*f) >= f*s
}

// Balance the chunks, or make all but the last the maximum width.
// Prefer the larger widths first when the division has a remainder.
func waveChunk(k, cap int, balanced bool) int {
	if k < 1 || cap < 1 {
		panic("wave depth")
	}
	if !balanced {
		return min(k, cap)
	}
	count := 1 + (k-1)/cap
	return 1 + (k-1)/count
}
