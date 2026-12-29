//go:build arm64 && !purego

package tritcarry

import "golang.org/x/sys/cpu"

//go:noescape
func stream87One(dst *int32, z, b *int8, m, k, rows int)

//go:noescape
func stream87Two(dst *int32, z, b *int8, m, k, rows int)

// The caller supplies a validated positive multiple of ten rows and
// exact slices, including only the full groups in this call.
func streamFive(dst []int32, z, b []int8, m, k, n, rows int, code WideCode) bool {
	if code != Half87 || rows != 10 && rows != 40 {
		return false
	}
	switch {
	case n == 1 && cpu.ARM64.HasASIMDDP:
		stream87One(&dst[0], &z[0], &b[0], m, k, rows)
	case n == 2 && cpu.ARM64.HasI8MM:
		stream87Two(&dst[0], &z[0], &b[0], m, k, rows)
	default:
		return false
	}
	return true
}
