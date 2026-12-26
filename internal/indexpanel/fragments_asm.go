//go:build !purego && ((arm64 && !armprobe) || (arm && arm.6 && armprobe && fragmentprobe))

package indexpanel

//go:noescape
func fragmentFill(out *uint32, ext *int8, starts *uint16, count, width int, last bool)
