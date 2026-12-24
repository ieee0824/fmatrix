//go:build !arm || !arm.6 || purego

package blockdot

import "fmatrix/colpair"

func orderedPairs(x []int8, pairs []colpair.Pair, buf []uint32) {
	scalarOrdered(x, pairs, buf)
}

func emitShared(dst []uint32, row []int8, pairs []colpair.Pair, shift uint) int {
	return scalarShared(dst, row, pairs, 0, shift)
}
