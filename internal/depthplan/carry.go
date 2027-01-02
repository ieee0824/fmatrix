package depthplan

import "slices"

// Turn describes one full-width band. Depths are listed in execution
// order. Traverse K forwards in even bands and backwards in odd ones.
// Retain the first In and the last Out terms (in that local order)
// across the preceding and following boundaries, respectively.
// Each retained term represents Cols contiguous words of the right panel.
type Turn struct {
	Rows, In, Out int
	Depths        []int
}

// Window is the live interval of right rows, in local depth order,
// during a call covering [at,at+d). The current interval, incoming
// rows not used yet and outgoing rows already used form one interval.
func (t Turn) Window(k, at, d int) (lo, hi int) {
	return min(at, k-t.Out), max(at+d, t.In)
}

// Retained counts saved right rows, not words and not CPU cache hits.
func Retained(turns []Turn) int64 {
	var sum int64
	for _, t := range turns {
		sum += int64(t.Out)
	}
	return sum
}

// FixedCarry minimizes right panel expansion over all depth orders for
// the supplied sequence of band heights and call sizes. In and Out of
// the input are ignored. Costs count whole rows and allow relocation.
// The returned depths share storage with the input. Invalid shapes,
// empty calls and infeasible schedules return nil.
func (s Shape) FixedCarry(plan []Turn) []Turn {
	if !s.possible() || len(plan) == 0 {
		return nil
	}
	k, w := s.Inner, int64(s.Cols)
	// At each band the complete set of limits consists of
	// In<=left, Out<=right, In+Out<=k+joint.
	type limits struct{ left, right, joint int }
	caps := make([]limits, len(plan))
	done := 0
	for i, t := range plan {
		if t.Rows <= 0 || t.Rows > s.Rows-done {
			return nil
		}
		done += t.Rows
		free := s.Words - int64(done)*w
		c := limits{k, k, k}
		at := 0
		for _, d := range t.Depths {
			if d <= 0 || d > k-at {
				return nil
			}
			avail := free - int64(t.Rows)*int64(d)
			if avail < w*int64(d) {
				return nil
			}
			p := int(min(avail/w, int64(k)))
			// Cap sums at k before forming them on 32-bit hosts.
			c.left = min(c.left, at+min(k-at, p))
			at += d
			c.right = min(c.right, k-at+min(at, p))
			c.joint = min(c.joint, p)
		}
		if at != k {
			return nil
		}
		caps[i] = c
	}
	if done != s.Rows {
		return nil
	}
	turns := slices.Clone(plan)
	in := 0
	for i, c := range caps {
		out := 0
		if i+1 < len(plan) {
			// Fill this edge first. Each extra row can cost at most
			// one row of the following edge and frees the next band.
			out = min(c.right, caps[i+1].left, k-in+min(in, c.joint))
		}
		turns[i].In, turns[i].Out = in, out
		in = out
	}
	return turns
}

// cacheBand works in units of one depth step. The unit can be a
// multiple of the original term. Free is rounded down accordingly.
type cacheBand struct {
	k, rows, w, calls int
	free              int64
}

// fill checks feasibility for a prescribed pair of boundary counts
// and optionally writes a witnessing sequence (in original terms).
// At a given prefix the greatest reachable next prefix is monotone.
// Leave one unit per later call, then take the greatest feasible step.
func (b cacheBand) fill(in, out, unit int, dst []int) bool {
	m, w := int64(b.rows), int64(b.w)
	if b.free < m+w*int64(max(in, out)) {
		return false
	}
	at, end := 0, b.k-out
	for i := range b.calls {
		// max(d, in-at, at+d-end, in-end) live right rows.
		// The first and third terms have slope one in d. The
		// second and fourth terms have slope zero.
		x := b.free - w*int64(max(0, at-end))
		y := b.free - w*int64(max(0, in-min(at, end)))
		d := int(min(x/(m+w), y/m, int64(b.k-at-(b.calls-1-i))))
		if d <= 0 {
			return false
		}
		if dst != nil {
			dst[i] = unit * d
		}
		at += d
	}
	return at == b.k
}

// FlexibleCarry minimizes expansion while retaining the heights and
// call counts of a partition. Depths can change. Every depth and carry
// count must be a multiple of unit. Band.Depth is ignored.
// For k=Inner/unit and c total calls, the frontier search costs O(k*c)
// operations and the traceback uses O(k*len(bands)) planning space.
// No planning arrays are needed by the matrix product itself.
func (s Shape) FlexibleCarry(bands []Band, unit int) []Turn {
	if !s.possible() || unit < 1 || s.Inner%unit != 0 || len(bands) == 0 {
		return nil
	}
	k := s.Inner / unit
	cache := make([]cacheBand, len(bands))
	done := 0
	for i, t := range bands {
		if t.Rows <= 0 || t.Rows > s.Rows-done || t.Calls < 1 || t.Calls > k {
			return nil
		}
		done += t.Rows
		free := (s.Words - int64(done)*int64(s.Cols)) / int64(unit)
		b := cacheBand{k, t.Rows, s.Cols, t.Calls, free}
		if !b.fill(0, 0, 1, nil) {
			return nil
		}
		cache[i] = b
	}
	if done != s.Rows {
		return nil
	}
	// previous[l] is the greatest saving through the preceding band
	// with carry AT MOST l. pos records the actual choice for that
	// prefix maximum. Larger values of l are accommodated by discarding
	// unused capacity. This also implements the zero boundary at entry.
	previous := []int64{0}
	pos := []int{0}
	parents := make([][]int, len(cache))
	for i, b := range cache {
		last := k
		if i+1 == len(cache) {
			last = 0
		}
		left := len(previous) - 1
		var score []int64
		var chosen []int
		for out := 0; ; out++ {
			for left >= 0 && !b.fill(left, out, 1, nil) {
				left--
			}
			if left < 0 {
				break
			}
			parents[i] = append(parents[i], pos[left])
			total := previous[left] + int64(out)
			pick := out
			if out > 0 && score[out-1] >= total {
				total, pick = score[out-1], chosen[out-1]
			}
			score = append(score, total)
			chosen = append(chosen, pick)
			if out == last {
				break
			}
		}
		previous, pos = score, chosen
	}
	turns := make([]Turn, len(cache))
	out := 0
	for i := len(cache) - 1; i >= 0; i-- {
		in := parents[i][out]
		b := cache[i]
		t := Turn{Rows: b.rows, In: in * unit, Out: out * unit, Depths: make([]int, b.calls)}
		if !b.fill(in, out, unit, t.Depths) {
			panic("carry traceback")
		}
		turns[i] = t
		out = in
	}
	return turns
}
