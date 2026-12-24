//go:build !purego

package blockdot

import "golang.org/x/sys/cpu"

// Natural layouts are padded to multiples of sixteen coefficients.
// SDOT takes signed bytes directly, four right rows per vector.
func naturalWords4(width int) int {
	if cpu.ARM64.HasASIMDDP {
		return width
	}
	return 2 * width
}

//go:noescape
func transpose4(b *int8, buf *uint32, groups, paired int)

func naturalRight4(b []int8, buf []uint32, paired bool) {
	if !cpu.ARM64.HasASIMDDP {
		denseRight4(b, buf)
		return
	}
	n, kind := len(b)/16, 0
	if paired {
		kind = 1
	}
	if n != 0 {
		transpose4(&b[0], &buf[0], n, kind)
	}
	clear(buf[4*n:])
	for j := 4 * n; j < len(b)/4; j++ {
		lane := j & 3
		if paired {
			lane = (lane >> 1) | ((lane & 1) << 1)
		}
		for c := range 4 {
			buf[4*n+c] |= uint32(uint8(b[4*j+c])) << (8 * lane)
		}
	}
}

//go:noescape
func dotDenseRows4(b *uint32, dst *int32, row *int8, width, m int)

func streamDense(dst []int32, buf []uint32, data []int8, stride int) bool {
	if !cpu.ARM64.HasASIMDDP {
		return false
	}
	dotDenseRows4(&buf[0], &dst[0], &data[0], stride, len(dst)/4)
	return true
}
