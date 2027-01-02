package depthplan

import "math"

// Staircase groups the unit jobs from the expansion lower bound into
// blocks of side about sqrt(M*w). Keep e of the K right rows during
// the turn. For each e in [1,min(K,M/2)] and F >= 2 M w this gives an
// explicit program with the leading term of the corresponding wide
// histogram. See docs/ONE_LIMIT.md for the additive error and how to
// choose e. Invalid inputs return nil.
//
// The short side of a strip is blocked. Subdivide its long side until
// a call and all live data fit. In particular the last K-e depths may
// need several calls each even after all output rows are initialized.
// This avoids a persistent rounding loss when w is fixed.
func (s Shape) Staircase(e int) []Visit {
	m, k, w := s.Rows, s.Inner, int64(s.Cols)
	if !s.possible() || e < 1 || e > min(k, m/2) || s.Words < 2*int64(m)*w {
		return nil
	}
	area := int64(m) * w
	side := int64(math.Sqrt(float64(area)))
	// A perfect square minus one may round to the square.
	if side*side > area {
		side--
	}
	step := min(m/2, int(side))
	var out []Visit
	space := func(done, right int) int64 {
		return s.Words - w*(int64(done)+int64(right))
	}
	// Extend completed rows to x, initializing h new rows with
	// terms [at,y). The whole prefix [0,y) is retained.
	rows := func(x, h, at, y int) {
		cap := space(x, y) / int64(h)
		for start := at; start < y; {
			d := int(min(int64(y-start), cap))
			if d <= 0 {
				panic("staircase width")
			}
			out = append(out, Visit{m - x, h, start, d, 0, y, start != at})
			start += d
		}
	}
	// Update an already initialized rectangle, traversing its rows
	// backwards. The active outputs can extend beyond this strip.
	depths := func(done, begin, h, at, d, lo, hi int) {
		cap := space(done, hi-lo) / int64(d)
		for h > 0 {
			t := int(min(int64(h), cap))
			if t <= 0 {
				panic("staircase height")
			}
			h -= t
			out = append(out, Visit{begin + h, t, at, d, lo, hi, true})
		}
	}

	// Grow a square to e, then an e-wide rectangle to height M-e.
	for x := 0; x < e; {
		h := min(step, e-x)
		if x == 0 {
			rows(h, h, 0, h)
		} else {
			rows(x+h, h, 0, x)
			depths(x+h, m-x-h, x+h, x, h, 0, x+h)
		}
		x += h
	}
	for x := e; x < m-e; {
		h := min(step, m-e-x)
		rows(x+h, h, 0, e)
		x += h
	}

	// In the final square, initialize each row block with the
	// matching diagonal block and all depths to its right. Then
	// complete the missing entries one depth block at a time.
	for j := 0; j < e; {
		h := min(step, e-j)
		rows(m-e+j+h, h, j, e)
		j += h
	}
	for end := (e - 1) / step * step; end > 0; end -= step {
		depths(m, 0, e-end, end-step, step, 0, end)
	}

	// Fresh depth blocks have disjoint B windows. Remove each as
	// soon as it has been applied to the full height.
	for at := e; at < k; {
		d := min(step, k-at)
		depths(m, 0, m, at, d, at, at+d)
		at += d
	}
	return out
}
