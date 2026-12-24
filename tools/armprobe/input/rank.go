package main

import "fmatrix/corner"

type extent struct{ start, stop int32 }

// Recover the maximal nonzero intervals independently of StarPlan.
func extents(entries []corner.Entry, owners, k int, reverse bool) [][]extent {
	out := make([][]extent, owners)
	values := make([]int64, owners)
	for _, e := range entries {
		i, t := e.Row, e.Col
		if reverse {
			i, t = t, i
		}
		row := out[i]
		if values[i] != 0 {
			row[len(row)-1].stop = t
		}
		values[i] += e.Value
		if values[i] != 0 {
			out[i] = append(row, extent{t, int32(k)})
		}
	}
	return out
}

// A full merge per cell is intentionally independent of the four
// persistent lists. Greedily matching the earliest overlapping pair
// leaves both endpoints unavailable to all later matches.
func rankCounts(a, b *corner.Matrix) (uint64, uint64) {
	m, k := a.Dims()
	_, n := b.Dims()
	rows := extents(a.Entries(nil), m, k, false)
	cols := extents(b.Entries(nil), n, k, true)
	var count, rank uint64
	for _, x := range rows {
		for _, y := range cols {
			i, j := 0, 0
			usedX, usedY := -1, -1
			for i < len(x) && j < len(y) {
				u, v := x[i], y[j]
				if u.start < v.stop && v.start < u.stop {
					count++
					if i != usedX && j != usedY {
						rank++
						usedX, usedY = i, j
					}
				}
				if u.stop <= v.stop {
					i++
				}
				if v.stop <= u.stop {
					j++
				}
			}
		}
	}
	return count, rank
}
