//go:build !purego

package tritcarry

import "golang.org/x/sys/cpu"

//go:noescape
func lookup28x4(dst *int32, z, w *int8, blocks, k int, tab *int8)

//go:noescape
func lookup28x6(dst *int32, z, w *int8, blocks, k int, tab *int8)

//go:noescape
func lookup28x8(dst *int32, z, w *int8, blocks, k int, tab *int8)

//go:noescape
func shift28x4(dst *int32, z, w *int8, blocks, k int)

//go:noescape
func shift28x6(dst *int32, z, w *int8, blocks, k int)

//go:noescape
func shift28x8(dst *int32, z, w *int8, blocks, k int)

// The caller validates dimensions, packs w and passes complete 10-row
// blocks. Table and shift share the same compressed left and row order.
func wide28(dst []int32, z, w []int8, m, k, n int, table bool) bool {
	if !cpu.ARM64.HasI8MM {
		return false
	}
	switch n {
	case 4:
		if table {
			lookup28x4(&dst[0], &z[0], &w[0], m/10, k, &table28[0])
		} else {
			shift28x4(&dst[0], &z[0], &w[0], m/10, k)
		}
	case 6:
		if table {
			lookup28x6(&dst[0], &z[0], &w[0], m/10, k, &table28[0])
		} else {
			shift28x6(&dst[0], &z[0], &w[0], m/10, k)
		}
	case 8:
		if table {
			lookup28x8(&dst[0], &z[0], &w[0], m/10, k, &table28[0])
		} else {
			shift28x8(&dst[0], &z[0], &w[0], m/10, k)
		}
	default:
		return false
	}
	return true
}
