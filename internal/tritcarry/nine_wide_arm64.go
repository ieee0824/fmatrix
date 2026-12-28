//go:build !purego

package tritcarry

import (
	"math"

	"golang.org/x/sys/cpu"
)

//go:noescape
func nine18x4(dst *int32, z, w *int8, blocks, k int)

// The left consists of complete 18-row groups only. The caller supplies
// the same 8-by-4 permutation of the current right as the wide readers.
func wideNine(dst []int32, z, w []int8, m, k int) bool {
	if !cpu.ARM64.HasI8MM || k < 128 || k > MaxInner || k%128 != 0 ||
		m < 18 || m%18 != 0 || m > math.MaxInt/k ||
		len(dst) != 4*m || len(z) != m/18*4*k || len(w) != 4*k {
		return false
	}
	nine18x4(&dst[0], &z[0], &w[0], m/18, k)
	return true
}
