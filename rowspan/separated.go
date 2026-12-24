package rowspan

// Run is a half-open maximal sequence of occupied slots.
type Run struct{ Start, End int }

// A span of occupied slots together with their number up to its start.
type anchor struct {
	Run
	before int
}

// Separated tries an exact shortcut for up to two isolated dense runs
// with possible outliers. Runs must be in increasing order and maximal.
// False means the shortcut is inapplicable or the given runs are invalid.
// A caller with valid runs can always fall back to TwoScan.AddRun.
func Separated(width, alignment int, runs []Run, objective Objective) (Double, bool) {
	return separated(width, alignment, runs, objective, true)
}

// SeparatedOne applies the same shortcut to at most one dense range.
func SeparatedOne(width, alignment int, runs []Run, objective Objective) (Choice, bool) {
	v, ok := separated(width, alignment, runs, objective, false)
	return v.oneChoice(), ok
}

func separated(width, alignment int, runs []Run, objective Objective, two bool) (Double, bool) {
	if width < 1 || width > MaxWidth || alignment < 1 || alignment > 2 || objective > Bytes {
		return Double{}, false
	}
	if len(runs) == 0 {
		return Double{}, true
	}
	// For mixed solutions the outermost eight slots must contain at
	// least q occupied ones. Otherwise dropping them strictly improves
	// the score, including the case where the interval disappears.
	q := 6
	if objective == Bytes {
		q = 5
	}
	var long [2]anchor
	n, total := 0, 0
	var prev Run
	for i, r := range runs {
		if r.Start < 0 || r.Start >= r.End || r.End > width || i != 0 && r.Start <= prev.End {
			return Double{}, false
		}
		if i != 0 && r.Start-prev.End < 7 && (r.End-r.Start != 1 || prev.End-prev.Start != 1) {
			return Double{}, false
		}
		if r.End-r.Start >= q {
			if n == 2 {
				return Double{}, false
			}
			long[n] = anchor{r, total}
			n++
		}
		total += r.End - r.Start
		prev = r
	}
	best := fullOptions(runs, total, alignment, objective, two)
	if n == 0 {
		return best, true
	}
	pad := (width + 7) &^ 7
	first := placements(long[0], long[0], pad, alignment, q)
	for _, w := range first {
		if w.length > 0 {
			best.consider(w, window{}, total, objective)
		}
	}
	if n == 2 {
		both := placements(long[0], long[1], pad, alignment, q)
		for _, w := range both {
			if w.length > 0 {
				best.consider(w, window{}, total, objective)
			}
		}
		// The two inner ends cannot both touch the same occupied run,
		// since joining across fully occupied slots would cost less.
		second := placements(long[1], long[1], pad, alignment, q)
		for _, v := range second {
			if v.length == 0 {
				continue
			}
			best.consider(v, window{}, total, objective)
			if !two {
				continue
			}
			for _, w := range first {
				if w.length > 0 {
					best.consider(w, v, total, objective)
				}
			}
		}
	}
	return best, true
}

// fullOptions also includes the all-indexed row. A two-range cover
// cannot win unless rounding the two parts separately saves a block.
// If so their rounded intervals fit without overlap.
func fullOptions(runs []Run, total, step int, obj Objective, two bool) Double {
	best := singleChoice(price(0, 0, total))
	mask := step - 1
	first := runs[0].Start &^ mask
	end := (runs[len(runs)-1].End + mask) &^ mask
	size := (end - first + 7) &^ 7
	best.consider(window{max(0, end-size), size, total}, window{}, total, obj)
	if !two {
		return best
	}
	for j := 1; j < len(runs); j++ {
		u := (runs[j-1].End + mask) &^ mask
		v := runs[j].Start &^ mask
		left := (u - first + 7) &^ 7
		right := (end - v + 7) &^ 7
		if left+right < size {
			// Only the sum of the two covered counts is used.
			best.consider(window{max(0, u-left), left, total}, window{end - right, right, 0}, total, obj)
		}
	}
	return best
}

// For a mixed solution touching a through b, feasible lengths are
// within -7..+2*(8-q) of the span. Shorter ones can be enlarged by
// eight, capturing at least seven more occupied slots. At fixed length
// choose the earliest feasible aligned minimizer of the two edge losses.
func placements(a, b anchor, pad, step, q int) (out [2]window) {
	u, v := a.Start, b.End
	mask := step - 1
	count := b.before + b.End - b.Start - a.before
	span := v - u
	for j := range out {
		length := (span &^ 7) + 8*j
		if length == 0 || length > span+2*(8-q) {
			continue
		}
		lo := (max(0, u+q-8, b.Start+q-length) + mask) &^ mask
		hi := min(pad-length, a.End-q, v+8-q-length) &^ mask
		if lo > hi {
			continue
		}
		x := (min(u, v-length) + mask) &^ mask
		if x > max(u, v-length) {
			x -= step
		}
		x = max(lo, min(hi, x))
		lost := max(0, x-u) + max(0, v-x-length)
		out[j] = window{x, length, count - lost}
	}
	return out
}

func (best *Double) consider(a, b window, total int, obj Objective) {
	length := a.length + b.length
	q := price(a.start, length, total-a.covered-b.covered)
	if b.length != 0 {
		q.Payload += 4
		q.Cost += 10
	}
	x, y := q.Cost-best.Cost, q.Payload-best.Payload
	if obj == Bytes {
		x, y = y, x
	}
	if x > 0 || x == 0 && y > 0 {
		return
	}
	if x == 0 && y == 0 {
		// Each contender has at least one range.
		if best.Length == 0 {
			return
		}
		if (b.length == 0) != (best.Length2 == 0) {
			if b.length != 0 {
				return
			}
		} else if length != best.Length+best.Length2 {
			if length > best.Length+best.Length2 {
				return
			}
		} else if a.start != best.Start {
			if a.start > best.Start {
				return
			}
		} else if a.length != best.Length {
			if a.length > best.Length {
				return
			}
		} else if b.start >= best.Second {
			return
		}
	}
	*best = Double{a.start, a.length, b.start, b.length, q.Exceptions, q.Payload, q.Cost}
}
