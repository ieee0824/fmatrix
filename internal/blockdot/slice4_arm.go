//go:build arm.6 && !purego

package blockdot

//go:noescape
func scanSlice(src *int8, length int) (first, end, count int)

//go:noescape
func emitSlice(dst *uint32, src *int8, length int) int

func naturalExtent(row []int8) extent {
	if len(row) == 0 {
		return scalarNaturalExtent(row)
	}
	first, end, count := scanSlice(&row[0], len(row))
	return extent{first, end, count}
}

func naturalEmit(dst []uint32, row []int8) int {
	if len(dst) == 0 || len(row) == 0 {
		return scalarNaturalEmit(dst, row)
	}
	// This private call receives the exact count from scanSlice on
	// the same unmodified source slice, up to 4096 words of output.
	return emitSlice(&dst[0], &row[0], len(row))
}
