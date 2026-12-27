//go:build !armprobe || quickprobe || widthprobe

package indexpanel

import "math/bits"

func projectionBytes(m, width int) int {
	// The product must fit an int before allocating.
	hi, lo := bits.Mul(uint(m), uint(width))
	if hi != 0 || lo > uint(^uint(0)>>1)-7 {
		return -1
	}
	return int((lo + 7) / 8)
}
