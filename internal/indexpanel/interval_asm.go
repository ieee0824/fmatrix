//go:build !purego && ((arm64 && !armprobe) || (arm && arm.6 && armprobe && intervalprobe))

package indexpanel

//go:noescape
func overlapFill(out *uint32, ext *int8, starts *uint16, count int, last bool)
