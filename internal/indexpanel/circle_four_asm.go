//go:build !purego && ((arm64 && !armprobe) || (arm && arm.6 && armprobe && fourprobe))

package indexpanel

const quartetVariants = ^uint(0)>>32 != 0

//go:noescape
func circleFourRows(dst *int32, low *uint64, tags *uint16, high *uint32, wide *uint64, table *uint32, rows, layout int)
