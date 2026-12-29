//go:build arm64 && !purego

package tritcarry

import "golang.org/x/sys/cpu"

//go:noescape
func lookup28One(dst *int32, z, b *int8, m, k int, lut *int8)

//go:noescape
func lookup28Two(dst *int32, z, b *int8, m, k int, lut *int8)

//go:noescape
func shift28One(dst *int32, z, b *int8, m, k int)

//go:noescape
func shift28Two(dst *int32, z, b *int8, m, k int)

// The common caller checks shapes. m is positive and divisible by ten,
// and k is a positive multiple of 128 no larger than MaxInner.
func stream28H(dst []int32, z, b []int8, m, k, n int, table bool) bool {
	switch {
	case n == 1 && cpu.ARM64.HasASIMDDP:
		if table {
			lookup28One(&dst[0], &z[0], &b[0], m, k, &table28[0])
		} else {
			shift28One(&dst[0], &z[0], &b[0], m, k)
		}
	case n == 2 && cpu.ARM64.HasI8MM:
		if table {
			lookup28Two(&dst[0], &z[0], &b[0], m, k, &table28[0])
		} else {
			shift28Two(&dst[0], &z[0], &b[0], m, k)
		}
	default:
		return false
	}
	return true
}
