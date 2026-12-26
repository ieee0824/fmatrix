package rowfrontier

import "fmatrix/internal/roworder"

// Cost covers the one-pass OrderedRefs4 schedule only. The first three
// counts refer to the exact, relaxed, and joint objectives R, L and J.
// Loop counts A32 row instructions. Bytes includes all wide counts.
type Cost struct {
	Reads, Relaxed, Joint int64
	Loop, Bytes           int64
}

// Count charges the given schedule including empty and repeated rows.
// The input rows must have passed roworder.Build.
func Count(rows [][]uint16, plan roworder.Plan) Cost {
	if len(rows) != len(plan.Visits) || len(rows) > 0 && !plan.Visits[0].Start {
		panic("rowfrontier: invalid visit count or first row")
	}
	var c Cost
	seen := make([]bool, len(rows))
	var prev []uint16
	var starts int64
	for _, v := range plan.Visits {
		if v.Row < 0 || v.Row >= len(rows) || seen[v.Row] {
			panic("rowfrontier: invalid output index")
		}
		seen[v.Row] = true
		next := rows[v.Row]
		c.Bytes += 4
		if v.Start {
			d := len(next)
			c.Reads += int64(d)
			c.Loop += int64(roworder.ARMStart(d))
			if d > 0 {
				starts++
			}
			if d >= 32768 {
				c.Bytes += 2
			}
		} else {
			x, y := roworder.Changes(prev, next)
			c.Reads += int64(x + y)
			c.Loop += int64(roworder.ARMChange(x, y))
			if x >= 128 || y >= 256 || x == 127 && y >= 254 {
				c.Bytes += 4
			}
		}
		prev = next
	}
	if c.Reads != plan.Reads {
		panic("rowfrontier: mismatched reference count")
	}
	if c.Reads == 0 {
		return Cost{}
	} // The all-zero decoder skips all headers and row instructions.
	c.Bytes += 2 * c.Reads
	c.Relaxed = c.Reads - starts
	c.Joint = 2*c.Reads + c.Relaxed
	return c
}

// Covers reports whether these lower bounds prove all three ratios for
// a candidate. False says nothing about the true gap.
func (lower Cost) Covers(candidate Cost) bool {
	return 8*candidate.Reads <= 9*lower.Reads && 8*candidate.Loop <= 9*lower.Loop &&
		20*candidate.Bytes <= 21*lower.Bytes
}

// Pick prefers fewer instructions, then fewer reads and then fewer bytes.
// It returns -1 if the available bounds certify none of the plans.
func (lower Cost) Pick(costs ...Cost) int {
	best := -1
	for i, x := range costs {
		if !lower.Covers(x) {
			continue
		}
		if best < 0 {
			best = i
			continue
		}
		y := costs[best]
		if x.Loop < y.Loop || x.Loop == y.Loop && (x.Reads < y.Reads || x.Reads == y.Reads && x.Bytes < y.Bytes) {
			best = i
		}
	}
	return best
}
