package factorgrid

// Boundaries numbered 1..d-1 are named after the leaf on their right.
// A guard charges one unit to each cut in [lo,hi] until any boundary
// in [first,last] is cut. Both ranges are closed and the latter always
// contains the former.
type pairGuard struct {
	lo, hi, first, last int
}

// A pair type consists of consecutive nonzero positions i,j in one
// output together with the two coefficients. Any ordered tree has to
// pay for each distinct type at the split first separating i from j.
//
// In the reversed-prefix order at j, all occurrences of the type are
// contiguous: the current symbol, the zeros, and the previous symbol
// form a common prefix. The last difference within the type lies before
// i. Each adjacent difference contributes one extra distinct left history
// until the cut separating that difference from i. The opposite scan
// counts distinct right histories. Summing the two excesses can double
// count, but it vanishes exactly at a cut with no excess whatsoever.
func mergeGuards(d, r int, entries []mergeEntry) (int, []pairGuard) {
	var guards []pairGuard
	count := 0
	for _, reverse := range []bool{false, true} {
		mergeHistory(d, r, entries, reverse, nil, func(i, j, h int) {
			if h > i {
				if !reverse {
					count++
				}
				return
			}
			if h == 0 {
				return
			}
			if !reverse {
				guards = append(guards, pairGuard{i + 1, j, h, j})
			} else {
				guards = append(guards, pairGuard{d - j, d - 1 - i, d - j, d - h})
			}
		})
	}
	return count, guards
}
