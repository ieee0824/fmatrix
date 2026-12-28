//go:build !purego

package tritspan

import "golang.org/x/sys/cpu"

//go:noescape
func spanMM(dst *int32, data, b, work *int8, m, k int)

//go:noescape
func pack16(dst, a *int8, strips, k int) bool

func pack(dst, a []int8, m, k int) bool {
	if m >= 16 && cpu.ARM64.HasASIMD {
		n := m &^ 15
		if !pack16(&dst[0], &a[0], n/16, k) {
			return false
		}
		dst, a, m = dst[n*k/4:], a[n*k:], m-n
	}
	return packGo(dst, a, m, k)
}

func mul(dst []int32, data, b, work []int8, m, k int) {
	if cpu.ARM64.HasI8MM {
		spanMM(&dst[0], &data[0], &b[0], &work[0], m, k)
		return
	}
	mulGo(dst, data, b, work, m, k)
}

//go:noescape
func pair16MM(dst *int32, data, b, work *int8, strips, k int)

func mulPair(dst []int32, data, b, work []int8, m, k int) {
	if cpu.ARM64.HasI8MM {
		pair16MM(&dst[0], &data[0], &b[0], &work[0], m/16, k)
		return
	}
	mulGo(dst, data, b, work, m, k)
}
