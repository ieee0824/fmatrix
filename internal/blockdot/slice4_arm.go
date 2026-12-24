//go:build arm.6 && !purego

package blockdot

//go:noescape
func scanSlice(src *int8, length int) (first, end, count int)

//go:noescape
func emitSlice(dst *uint32, src *int8, length int) int

//go:noescape
func mask64(src *int8, dst *uint32, groups int)

//go:noescape
func mask64Skew(src *int8, dst *uint32, groups int)

func naturalMask(dst []uint32, row []int8) {
	n := len(row) / 64
	if n == 0 {
		scalarMask(dst, row)
		return
	}
	if wordAligned(row) {
		mask64(&row[0], &dst[0], n)
	} else {
		mask64Skew(&row[0], &dst[0], n)
	}
	if len(row)%64 != 0 {
		scalarMask(dst[n:], row[64*n:])
	}
}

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
