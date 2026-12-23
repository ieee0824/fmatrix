package corner

import "slices"

// A schedule forgets the heights but keeps *every* change between
// distinct nonzero heights. Moving from +1 to -1 starts a new interval.
type boundary struct{ start, end int32 }

type schedule struct {
	times  []boundary
	copies int
}

func compareTimes(a, b []boundary) int {
	return slices.CompareFunc(a, b, func(x, y boundary) int {
		if x.start != y.start {
			return int(x.start - y.start)
		}
		return int(x.end - y.end)
	})
}

// The input is sorted by owner, then time. Adjacent equal schedules
// need no sorting, even if the signed heights differ throughout.
// The length buckets keep the worst-case comparison work logarithmic
// per boundary, including for a mix of very short and very long rows.
func schedules(entries []Entry, owners, k int) []schedule {
	out := make([]schedule, 0, min(len(entries), owners))
	buf := make([]boundary, 0, len(entries))
	for len(entries) > 0 {
		id := entries[0].Row
		var value int64
		start := len(buf)
		for len(entries) > 0 && entries[0].Row == id {
			e := entries[0]
			entries = entries[1:]
			if value != 0 {
				buf[len(buf)-1].end = e.Col
			}
			value += e.Value
			if value != 0 {
				buf = append(buf, boundary{e.Col, int32(k)})
			}
		}
		times := buf[start:len(buf):len(buf)]
		if len(out) > 0 && slices.Equal(times, out[len(out)-1].times) {
			out[len(out)-1].copies++
			buf = buf[:start]
		} else {
			out = append(out, schedule{times, 1})
		}
	}
	slices.SortFunc(out, func(x, y schedule) int { return len(x.times) - len(y.times) })
	all := out
	n := 0
	for len(out) > 0 {
		end := 1
		for end < len(out) && len(out[end].times) == len(out[0].times) {
			end++
		}
		group := out[:end]
		slices.SortFunc(group, func(x, y schedule) int { return compareTimes(x.times, y.times) })
		for _, s := range group {
			if n > 0 && slices.Equal(all[n-1].times, s.times) {
				all[n-1].copies += s.copies
			} else {
				all[n] = s
				n++
			}
		}
		out = out[end:]
	}
	return all[:n]
}
