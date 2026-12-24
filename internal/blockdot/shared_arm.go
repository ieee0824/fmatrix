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
