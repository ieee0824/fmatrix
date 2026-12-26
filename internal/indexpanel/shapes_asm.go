//go:build !purego && ((arm64 && !armprobe) || (arm && arm.6 && armprobe && shapeprobe))

package indexpanel

//go:noescape
func shapeFill(out *uint32, ext *int8, starts, counts *uint16, regions int, last bool)
