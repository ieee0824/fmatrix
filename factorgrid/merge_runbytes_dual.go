package factorgrid

// Penalize each extra retained gate by t/s on top of the linear price.
// Integer arithmetic and consistent ties make loss nonincreasing in t.
type byteRunDual struct {
	value int64
	loss  int
}

func (v byteRunDual) less(w byteRunDual) bool {
	return v.value < w.value || v.value == w.value && v.loss < w.loss
}

// Two bytes per row suffice to reproduce a price minimizer. The bit
// for a label says whether to continue that label instead of restarting
// from the preceding row's overall winner.
type byteRunLink struct{ winner, continued byte }

func (b byteRunModel) priced(limit int, s, t int64, trace []byteRunLink) byteRunDual {
	var states [2][8]byteRunDual
	var best byteRunDual
	old, count := 0, 0
	for i, c := range b.cap {
		prev, now := &states[(i+1)&1], &states[i&1]
		fresh := best
		fresh.value += 64 * s
		var link byteRunLink
		n := runChoices(c, limit)
		for d := 0; d < n; d++ {
			v := fresh
			j := runArity(old, runArity(c, d))
			if j >= 0 && j < count && prev[j].less(v) {
				v = prev[j]
				link.continued |= 1 << d
			}
			v.value += 17 * s * int64(d)
			if c != 0 {
				v.value += t * int64(d)
				v.loss += d
			}
			now[d] = v
			if d == 0 || v.less(best) {
				link.winner, best = byte(d), v
			}
		}
		if trace != nil {
			trace[i] = link
		}
		old, count = c, n
	}
	return best
}

func (b byteRunModel) recover(path []byte, trace []byteRunLink) {
	d := int(trace[len(trace)-1].winner)
	for i := len(trace) - 1; i >= 0; i-- {
		path[i] = byte(d)
		if i == 0 {
			break
		}
		if trace[i].continued&(1<<d) != 0 {
			d = runArity(b.cap[i-1], runArity(b.cap[i], d))
		} else {
			d = int(trace[i-1].winner)
		}
	}
}

func runSwitch(a, b int) int {
	if a != b {
		return 1
	}
	return 0
}

// Join a prefix of left to a suffix of right. Also try every permitted
// label on the joining row, including its original choice on each side.
// For the first row, prev=-1 accounts for the initial header.
func (b byteRunModel) splice(dst, left, right []byte, best, limit int) int {
	v := b.measure(right)
	cut, choice, prev := -1, 0, -1
	for i, c := range b.cap {
		old, next := runArity(c, int(right[i])), -1
		if i+1 < len(b.cap) {
			next = runArity(b.cap[i+1], int(right[i+1]))
		}
		// A fictitious edge to -1 at the end cancels in the difference.
		base := v
		base.runs -= runSwitch(prev, old) + runSwitch(old, next)
		if c == 0 {
			base.rolled -= int(right[i])
		} else {
			base.loss -= int(right[i])
		}
		for d := 0; d < runChoices(c, limit); d++ {
			k := runArity(c, d)
			u := base
			u.runs += runSwitch(prev, k) + runSwitch(k, next)
			if c == 0 {
				u.rolled += d
			} else {
				u.loss += d
			}
			if d == int(left[i]) {
				v = u
			}
			if u.loss <= b.budget && b.bytes(u, 2) < best {
				best, cut, choice = b.bytes(u, 2), i, d
			}
		}
		prev = runArity(c, int(left[i]))
	}
	if cut >= 0 {
		copy(dst[:cut], left[:cut])
		dst[cut] = byte(choice)
		copy(dst[cut+1:], right[cut+1:])
	}
	return best
}

// Search adjacent integer prices with a common denominator s. The
// splice just before the first budget excess lies within 112 eighths
// of a byte of the dual bound before rounding. See MERGE_RUN_PRICE.md.
func (b byteRunModel) crossing(dst []byte, limit int) int {
	var s int64
	for _, c := range b.cap {
		if c > 0 {
			s += int64(min(limit, c-1))
		}
	}
	// Called only when the relaxed short solution exceeded the budget,
	// so s >= 1. At 17+112 > 2*64 even one extra gate is too dear.
	lo, hi := int64(0), 112*s
	cross := b.priced(limit, s, lo, nil).loss > b.budget
	if cross {
		for hi-lo > 1 {
			mid := (lo + hi) / 2
			if b.priced(limit, s, mid, nil).loss > b.budget {
				lo = mid
			} else {
				hi = mid
			}
		}
	}
	trace := make([]byteRunLink, len(b.cap))
	h := make([]byte, len(b.cap))
	v := b.priced(limit, s, lo, trace)
	b.recover(h, trace)
	current := b.measure(dst)
	best := b.bytes(current, b.width(current))
	if cross {
		l := make([]byte, len(b.cap))
		b.priced(limit, s, hi, trace)
		b.recover(l, trace)
		best = b.splice(dst, h, l, best, limit)
		b.splice(dst, l, h, best, limit)
	} else {
		b.splice(dst, h, h, best, limit)
	}

	// The short price is even. Round the lower bound up to that lattice.
	// Subtract the resource penalty before adding the constant terms:
	// the all-expanded path bounds the scaled minimum by 64*m*s.
	lower := (v.value - lo*int64(b.budget) + s - 1) / s
	return int(2 * ((17*int64(b.base) + 65*int64(b.products) + lower + 15) / 16))
}
