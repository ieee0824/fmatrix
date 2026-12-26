//go:build !purego && ((arm64 && !armprobe) || (arm && arm.6 && armprobe && bandprobe))

package indexpanel

//go:noescape
func bandFill(out *uint32, ext *int8, distances *byte, count int)
