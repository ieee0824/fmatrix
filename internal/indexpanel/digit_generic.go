//go:build (purego || !arm64) && (!armprobe || digitprobe)

package indexpanel

func digitNativeCross(dst []int32, left, right []uint32, exact bool) bool {
	// ARMv6 SADD16 already wraps each halfword separately. Other
	// generic builds use the equivalent Go implementation.
	return cartNativeCross(dst, left, right)
}

func digitNativePatch(dst []int32, x uint64) bool { return false }
