//go:build !armprobe || insideprobe

package indexpanel

type InsideFormat byte

const (
	InsideRows InsideFormat = iota + 1
	InsideDigits
	InsideEither
)

// Separate interventions on the cross and the signed lists. In all
// cases the immutable plan and the destination layout stay identical.
func (p *RaggedPlan) InsideKernel(cross, streams bool) *InsidePlan {
	return &InsidePlan{(*AxisPlan)(p), false, cross, streams}
}

func (z *InsidePlan) Corrections() int {
	if !z.p.Encoded() {
		return 0
	}
	if z.digits {
		_, n := (*TailPlan)(z.p).Profile()
		return n
	}
	return (*RaggedPlan)(z.p).Corrections()
}

func (z *InsidePlan) HasDigits() bool { return z.digits }

// The width-specific scratch fee is constant across the two projections.
// Translate the incumbent into the old units just for that call, and
// translate the result back before considering a different width.
func (t *raggedBuilder) leftRows(limit int) axisChoice {
	root := 1
	for (root+1)*(root+1) <= t.m {
		root++
	}
	best := axisChoice{score: limit}
	for _, step := range []int{-1, 1} {
		start := root
		if step > 0 {
			start++
		}
		for q := start; q >= 2 && q < t.m; q += step {
			s := shapeForWidth(t.m, q)
			if 4+s.a+s.b > best.score {
				break
			}
			fee := 8 * (s.a + s.b)
			best.score += fee
			best = t.tryWidth(best, s, true)
			best.score -= fee
		}
	}
	return best
}

// Match the two formats at equal price per byte. A conventional fallback
// wins any tie in bytes. Between encodings prefer fewer corrections, then
// two axes. A path's canonical split minimizes the temporary table span,
// even though those table cells now reside in the common destination.
func insideSearch(x []int8, t *raggedBuilder, limit int, format InsideFormat) *InsidePlan {
	p := &AxisPlan{m: t.m, k: t.k}
	var rows axisChoice
	if format != InsideDigits {
		rows = t.leftRows(limit)
		if rows.q != 0 {
			limit = min(limit, rows.score+1)
		}
	}
	if format != InsideRows {
		u := newTail(t, limit)
		u.borrow = true
		path := u.solveTail()
		if path.q != 0 && (rows.q == 0 || path.score < rows.score || path.score == rows.score && path.errors < rows.errors) {
			path.score += path.scratch(t.m)
			p.data = u.encodeTail(x, path, RadixMin)
			// Reserve the top bit of the existing mode byte for the
			// digit format. There is no additional format byte.
			p.data[0] |= 0x80
			return (*TailPlan)(p).Inside(true)
		}
	}
	if rows.q != 0 {
		rows.score += 8 * (rows.q + (t.m+rows.q-1)/rows.q)
		p.data = t.encodeRagged(x, rows, AxisMin)
		return (*RaggedPlan)(p).Inside(true)
	}
	return nil
}

// PackInside minimizes resident bytes when table entries are borrowed
// from dst. An eight-bit LUT fallback still needs its ordinary scratch.
func PackInside(x []int8, m, k int, format InsideFormat) (*InsidePlan, error) {
	if m < 1 || m > 65535 || k < 1 || k > 128 || len(x) != m*k || format < InsideRows || format > InsideEither {
		return nil, ErrShape
	}
	s, d, err := axisInput(x, m, k, 3)
	if err != nil {
		return nil, err
	}
	limit := (m + 2048) * ((k + 7) / 8)
	if d >= 0 {
		limit = m * d
	}
	if m >= 3 && limit > 0 {
		if z := insideSearch(x, newRagged(s), limit, format); z != nil {
			return z, nil
		}
	}
	p := &AxisPlan{m: m, k: k}
	if d >= 0 {
		p.direct, err = PackDirect(x, m, k)
	} else {
		p.lut, err = PackBinaryLUT(x, m, k, 8)
	}
	return &InsidePlan{p: p}, err
}
