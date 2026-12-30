//go:build arm64 && !purego

package tritcarry

import "golang.org/x/sys/cpu"

//go:noescape
func routeLinearOne(dst *int32, z, b *int8, m, k, rows int, order *uint16)

//go:noescape
func routeLinearTwo(dst *int32, z, b *int8, m, k, rows int, order *uint16)

//go:noescape
func routeLookupOne(dst *int32, z, b *int8, m, k int, lut *int8, order *uint16)

//go:noescape
func routeLookupTwo(dst *int32, z, b *int8, m, k int, lut *int8, order *uint16)

// All order entries are verified relative ten-row indices into this
// window, whose compressed and output slices may span more than m rows.
func route28Stream(dst []int32, z, b []int8, order []uint16, k, n int, linear bool) bool {
	m := len(order) * 10
	switch {
	case n == 1 && cpu.ARM64.HasASIMDDP:
		if linear {
			routeLinearOne(&dst[0], &z[0], &b[0], m, k, 40, &order[0])
		} else {
			routeLookupOne(&dst[0], &z[0], &b[0], m, k, &table28[0], &order[0])
		}
	case n == 2 && cpu.ARM64.HasI8MM:
		if linear {
			routeLinearTwo(&dst[0], &z[0], &b[0], m, k, 40, &order[0])
		} else {
			routeLookupTwo(&dst[0], &z[0], &b[0], m, k, &table28[0], &order[0])
		}
	default:
		return false
	}
	return true
}
