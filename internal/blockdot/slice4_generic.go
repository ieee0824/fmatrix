//go:build !arm || !arm.6 || purego

package blockdot

func naturalExtent(row []int8) extent          { return scalarNaturalExtent(row) }
func naturalEmit(dst []uint32, row []int8) int { return scalarNaturalEmit(dst, row) }
