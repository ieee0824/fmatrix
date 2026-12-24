//go:build arm.6 && !purego

package blockdot

import "fmatrix/colpair"

//go:noescape
func gatherPairs(x *int8, pairs *colpair.Pair, dst *uint32, n int)

func orderedPairs(x []int8, pairs []colpair.Pair, buf []uint32) {
	end := len(pairs)
	if end > 0 && pairs[end-1].Second < 0 {
		end--
	}
	n := end / 4
	if n != 0 {
		gatherPairs(&x[0], &pairs[0], &buf[0], n)
	}
	scalarOrdered(x, pairs[4*n:], buf[4*n:])
}

//go:noescape
func emitPairs(dst *uint32, row *int8, pairs *colpair.Pair, n, offset int) int

//go:noescape
func emitPairsPanel(dst *uint32, row *int8, pairs *colpair.Pair, n, offset int) int

func emitShared(dst []uint32, row []int8, pairs []colpair.Pair, shift uint) int {
	end := len(pairs)
	if end > 0 && pairs[end-1].Second < 0 {
		end--
	}
	used, at := 0, 0
	// Even a disagreement with the counting pass must not allow an
	// assembly store past dst. Reserve for a fully nonzero chunk.
	for {
		n := min(end-at, len(dst)-used) / 4
		if n == 0 {
			break
		}
		if shift == panelPairShift {
			used += emitPairsPanel(&dst[used], &row[0], &pairs[at], n, at)
		} else {
			used += emitPairs(&dst[used], &row[0], &pairs[at], n, at)
		}
		at += 4 * n
	}
	return used + scalarShared(dst[used:], row, pairs[at:], at, shift)
}
