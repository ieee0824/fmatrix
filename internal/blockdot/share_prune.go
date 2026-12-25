//go:build armprobe || chainbench

package blockdot

import "math"

// need[u] is the fewest users that can earn a strict discount at
// SOME cardinality in 2..u. The opening cost need not be affine.
type sharePruneNeed [257]int

func (need *sharePruneNeed) prepare(limit int, p sharePrice) {
	need[0], need[1] = math.MaxInt, math.MaxInt
	for t := 2; t <= limit; t++ {
		x := need[t-1]
		if rate := p.point*t - p.reference; rate > 0 {
			x = min(x, max(2, 1+p.opening(t)/rate))
		}
		if p.guard && t == 2 {
			x = 11
		}
		need[t] = x
	}
}

// One signed word per virtual row. The magnitude holds the 1-based
// last column and an 8-bit count of consecutive qualifying pairs.
// A negative sign marks a survivor. It still contributes to later
// pair frequencies. For Cut4, 65536 columns fit even on 32-bit ARM.
func (need *sharePruneNeed) mark(ptr, ids, rows []int, limit int) (active, kept int) {
	var freq [256]int
	var touched [256]uint8
	for end := 1; end < len(ptr); end++ {
		col := ids[ptr[end-1]:ptr[end]]
		n := 0
		for _, g := range col {
			old := rows[g]
			if old == 0 {
				active++
				continue
			}
			d := end - (max(old, -old) >> 8)
			if d < limit {
				if freq[d] == 0 {
					touched[n] = uint8(d)
					n++
				}
				freq[d]++
			}
		}
		for _, g := range col {
			old := rows[g]
			if old < 0 {
				rows[g] = -(end << 8)
				continue
			}
			next := end << 8
			d := end - (old >> 8)
			if old != 0 && d < limit {
				q, u := freq[d], limit-d+1
				if q >= need[u] {
					// At the last point of a profitable support all
					// preceding pairs of that support must qualify.
					r := min(255, (old&255)+1)
					if q >= need[min(r+1, u)] {
						next = -next
						kept++
					} else {
						next |= r
					}
				}
			}
			rows[g] = next
		}
		for _, d := range touched[:n] {
			freq[d] = 0
		}
	}
	return active, kept
}

// sharePruned deletes whole virtual rows only. It preserves all column
// coordinates and the complete tie rule of sharePlan. The linear bound
// is for screening and compaction, before the remaining search.
func sharePruned(ptr, ids []int, groups, limit int, p sharePrice) ([]int, int64) {
	k := len(ptr) - 1
	if k == 0 {
		return nil, 0
	}
	limit = min(limit, k)
	direct := func() ([]int, int64) {
		// Fill from the right to respect the last-block tie rule.
		ends := make([]int, (k+limit-1)/limit)
		for i := range ends {
			ends[i] = k - (len(ends)-1-i)*limit
		}
		return ends, int64(len(ids)) * int64(p.point)
	}
	var need sharePruneNeed
	need.prepare(limit, p)
	if groups < need[limit] || len(ids) < p.minimum {
		return direct()
	}
	rows := make([]int, groups)
	active, kept := need.mark(ptr, ids, rows, limit)
	if kept < need[limit] {
		return direct()
	}
	if kept == active {
		// Empty groups do not justify copying every list.
		return sharePlan(ptr, ids, groups, limit, p)
	}
	// Reuse the screening words as a 1-based row mapping.
	n := 0
	for g, v := range rows {
		if v < 0 {
			n++
			rows[g] = n
		} else {
			rows[g] = 0
		}
	}
	prefix := make([]int, k+1)
	peak := 0
	for j := range k {
		total := prefix[j]
		for _, g := range ids[ptr[j]:ptr[j+1]] {
			if rows[g] != 0 {
				total++
			}
		}
		prefix[j+1] = total
		peak = max(peak, total-prefix[max(0, j+1-limit)])
	}
	if peak < p.minimum {
		return direct()
	}
	live := make([]int, 0, prefix[k])
	for _, g := range ids {
		if v := rows[g]; v != 0 {
			live = append(live, v-1)
		}
	}
	ends, cost := sharePlan(prefix, live, kept, limit, p)
	return ends, cost + int64(len(ids)-len(live))*int64(p.point)
}
