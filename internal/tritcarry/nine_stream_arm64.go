//go:build arm64 && !purego

package tritcarry

import "golang.org/x/sys/cpu"

//go:noescape
func streamNineDot(dst *int32, z, b *int8, pairs, singles, k int)

//go:noescape
func streamNineMM(dst *int32, z, b *int8, pairs, singles, k int)

// The caller supplies validated, disjoint slices for the full 18-row
// blocks. A pair of blocks shares one pass over the row-major right.
func streamNine(dst []int32, z, b []int8, m, k, n, rows int) bool {
	pairs, singles := 0, m/18
	if rows == 36 {
		pairs, singles = singles/2, singles%2
	} else if rows != 18 {
		return false
	}
	switch {
	case n == 1 && cpu.ARM64.HasASIMDDP:
		streamNineDot(&dst[0], &z[0], &b[0], pairs, singles, k)
	case n == 2 && cpu.ARM64.HasI8MM:
		streamNineMM(&dst[0], &z[0], &b[0], pairs, singles, k)
	default:
		return false
	}
	return true
}
