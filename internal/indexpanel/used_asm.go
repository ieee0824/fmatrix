//go:build !purego && ((arm64 && !armprobe) || (arm && arm.6 && armprobe && usedprobe))

package indexpanel

//go:noescape
func usedJoin(dst *uint32, offsets *uint16, a, b *uint32, n int)
