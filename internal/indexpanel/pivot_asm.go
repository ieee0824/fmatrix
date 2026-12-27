//go:build !purego && ((arm64 && !armprobe) || (arm && arm.6 && armprobe && pivotprobe))

package indexpanel

//go:noescape
func pivotBlock(out *uint32, b *int8, indices *byte, width int, anchor *int8, bias int)
