//go:build !purego && ((arm64 && !armprobe) || (arm && arm.6 && armprobe && circletenprobe))

package indexpanel

//go:noescape
func circleTenRows(dst *int32, low *uint64, tags *uint16, high, table *uint32, rows int)
