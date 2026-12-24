package main

import "fmatrix/corner"

// Entry 0 counts all centers. Later entries count windows beginning
// on either side. Unlike the guest this enumerates individual edges.
type directWindows [4][2]uint64

func windowOracle(a, b *corner.Matrix) *directWindows {
	m, k := a.Dims()
	_, n := b.Dims()
	rows := extents(a.Entries(nil), m, k, false)
	cols := extents(b.Entries(nil), n, k, true)
	var counts directWindows
	for _, x := range rows {
		for _, y := range cols {
			counts.pair(x, y)
		}
	}
	return &counts
}

// Adjacent overlapping pairs in time share an endpoint iff they are
// in the same component. Coalesce equal parents and close the previous
// one only on reaching a new parent. A single-child parent followed by
// another parent in the same component extends the current run.
func (w *directWindows) pair(x, y []extent) {
	row, col, side := -1, -1, -1
	degree, run := 0, 0
	for i, j := 0, 0; i < len(x) && j < len(y); {
		a, b := x[i], y[j]
		if a.start < b.stop && b.start < a.stop {
			parent := 0
			if a.start > b.start {
				parent = 1
			}
			if parent == side && (side == 0 && row == i || side == 1 && col == j) {
				degree++
			} else {
				if (i == row || j == col) && degree == 1 {
					run++
					for t := 1; t <= min(run, len(w)-1); t++ {
						w[t][side^((t-1)&1)]++
					}
				} else {
					run = 0
				}
				side, degree = parent, 1
				w[0][side]++
			}
			row, col = i, j
		}
		if a.stop <= b.stop {
			i++
		}
		if b.stop <= a.stop {
			j++
		}
	}
}
