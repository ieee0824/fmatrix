//go:build !arm || !arm.6 || purego

package blockdot

func naturalExtent(row []int8) extent          { return scalarNaturalExtent(row) }
func naturalEmit(dst []uint32, row []int8) int { return scalarNaturalEmit(dst, row) }
func naturalMask(dst []uint32, row []int8)     { scalarMask(dst, row) }
