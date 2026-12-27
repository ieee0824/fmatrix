// Package striporder minimizes the memory used by uniformly spaced,
// overlapping 256-entry lookup windows, with up to sixteen groups.
package striporder

import "math/bits"

const (
	limit     = 256
	maxGroups = 16
)

// Plan assigns positions i to the original table Order[i]. Only the
// first len(q) indices are used. Words is the exclusive highest address.
type Plan struct {
	Order       [maxGroups]uint8
	Step, Words int
}

func ceiling(x, d int) int {
	if x <= 0 {
		return 0
	}
	return 1 + (x-1)/d
}

func (p Plan) Size(q []int) (int, bool) {
	if p.Step < 0 || p.Step > limit || len(q) < 1 || len(q) > maxGroups {
		return 0, false
	}
	seen, end := 0, 0
	for i, b := range p.Order[:len(q)] {
		j := int(b)
		if j >= len(q) || seen&(1<<j) != 0 || q[j] < 1 || q[j] > limit {
			return 0, false
		}
		seen |= 1 << j
		end = max(end, i*p.Step) + q[j]
		if end > i*p.Step+limit {
			return 0, false
		}
	}
	return end, true
}

func tighten(q []int, order [maxGroups]uint8) Plan {
	p := Plan{Order: order}
	for i := range q {
		v := 0
		for j := i; j < len(q); j++ {
			v += q[order[j]]
			if j > i {
				p.Step = max(p.Step, ceiling(v-limit, j-i))
			}
		}
	}
	p.Words, _ = p.Size(q)
	return p
}

// Positive residuals in descending order of demand, resets in ascending
// order. Of the unprocessed items, first try the largest, then the smallest.
func greedy(q []int, total, lower int) Plan {
	var ids, order [maxGroups]uint8
	for i := range q {
		ids[i] = uint8(i)
		for j := i; j > 0 && q[ids[j-1]] < q[ids[j]]; j-- {
			ids[j], ids[j-1] = ids[j-1], ids[j]
		}
	}
	if len(q) == 1 {
		return tighten(q, ids)
	}
	h := (len(q) - 1) / 2
	step := min(limit, max(lower, ceiling(total-limit-2*h, len(q)-1-h)))
	first, last, y := 0, len(q)-1, 0
	for i := range q {
		if q[ids[first]] > step && y+q[ids[first]] <= limit {
			order[i] = ids[first]
			first++
		} else {
			order[i] = ids[last]
			last--
		}
		y = max(0, y+q[order[i]]-step)
	}
	return tighten(q, order)
}

// endpoint minimizes E for one fixed pitch, not max(E - n*step, 0).
// Each proper subset needs only the excess y after advancing the base.
// For step>=2 this is 0..254. The byte 255 marks an impossible subset.
// The top bit of mask is a pivot. On reaching the second half of the
// loop, all predecessors containing the pivot have been updated already.
// The predecessor removing the pivot is exactly the byte about to be
// overwritten. This halves the size of the scratch table.
func endpoint(q []int, step int, work []byte) (int, int) {
	n := len(q)
	full := 1<<n - 1
	index := full >> 1
	work[0] = 0
	for mask := 1; mask <= full; mask++ {
		end, last := limit+1, -1
		for bitsLeft := mask; bitsLeft != 0; bitsLeft &= bitsLeft - 1 {
			j := bits.TrailingZeros(uint(bitsLeft))
			y := work[(mask^(1<<j))&index]
			if y != 255 && int(y)+q[j] < end {
				end, last = int(y)+q[j], j
			}
		}
		if mask == full {
			if last < 0 {
				return 0, -1
			}
			return (n-1)*step + end, last
		}
		if last < 0 {
			work[mask&index] = 255
		} else {
			work[mask&index] = byte(max(0, end-step))
		}
	}
	panic("empty subset")
}

type score func([]int, int, []byte) (int, int)

func unpack(q []int, step int, work []byte, eval score) Plan {
	result := Plan{Step: step}
	var sizes [maxGroups]int
	var ids [maxGroups]uint8
	copy(sizes[:], q)
	for i := range q {
		ids[i] = uint8(i)
	}
	for n := len(q); n > 0; n-- {
		end, j := eval(sizes[:n], step, work)
		if n == len(q) {
			result.Words = end
		}
		result.Order[n-1] = ids[j]
		ids[j], sizes[j] = ids[n-1], sizes[n-1]
	}
	return result
}

// Solve returns the shortest layout at the minimum feasible step, the
// shortest layout at any step (ties by step), and a small-memory greedy
// comparison. The two exact optima do not have to agree.
func Solve(q []int) (narrow, short, quick Plan, ok bool) {
	return solve(q, func(n int) int { return 1 << (n - 1) }, endpoint)
}

func solve(q []int, size func(int) int, eval score) (narrow, short, quick Plan, ok bool) {
	n := len(q)
	if n < 1 || n > maxGroups {
		return
	}
	total, smallest := 0, limit
	for _, v := range q {
		if v < 1 || v > limit {
			return
		}
		total += v
		smallest = min(smallest, v)
	}
	lo := ceiling(total-limit, max(1, n-1))
	quick = greedy(q, total, lo)
	if lo <= 1 {
		// All demands are at least one. There can be no idle space at
		// these pitches and the final window is the tightest constraint.
		return quick, quick, quick, true
	}
	work := make([]byte, size(n))
	hi := quick.Step
	for lo < hi {
		mid := (lo + hi) / 2
		if _, last := eval(q, mid, work); last < 0 {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	narrow = unpack(q, lo, work, eval)
	best, step := narrow.Words, lo
	// Later steps do not necessarily improve the best final endpoint.
	// They cannot help once even a last table of minimum size is too far.
	for p := lo + 1; p <= limit && best > total && (n-1)*p+smallest < best; p++ {
		if end, j := eval(q, p, work); j >= 0 && end < best {
			best, step = end, p
		}
	}
	short = narrow
	if step != lo {
		short = unpack(q, step, work, eval)
	}
	return narrow, short, quick, true
}
