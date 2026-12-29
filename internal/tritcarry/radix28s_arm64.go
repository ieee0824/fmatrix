//go:build arm64 && !purego

package tritcarry

import "golang.org/x/sys/cpu"

//go:noescape
func lookup28Dot(dst *int32, z, b *int8, triples, singles, k int, lookup *int8)

//go:noescape
func lookup28MM(dst *int32, z, b *int8, triples, singles, k int, lookup *int8)

//go:noescape
func shift28Dot(dst *int32, z, b *int8, triples, singles, k int)

//go:noescape
func shift28MM(dst *int32, z, b *int8, triples, singles, k int)

// The caller supplies exact slices and positive, validated multiples of
// ten rows and 128 inner positions. The right is already row-major.
func stream28S(dst []int32, z, b []int8, m, k, n, rows int, table bool) bool {
	triples, singles := 0, m/10
	if rows == 30 {
		triples, singles = singles/3, singles%3
	} else if rows != 10 {
		return false
	}
	switch {
	case n == 1 && cpu.ARM64.HasASIMDDP:
		if table {
			lookup28Dot(&dst[0], &z[0], &b[0], triples, singles, k, &table28[0])
		} else {
			shift28Dot(&dst[0], &z[0], &b[0], triples, singles, k)
		}
	case n == 2 && cpu.ARM64.HasI8MM:
		if table {
			lookup28MM(&dst[0], &z[0], &b[0], triples, singles, k, &table28[0])
		} else {
			shift28MM(&dst[0], &z[0], &b[0], triples, singles, k)
		}
	default:
		return false
	}
	return true
}
