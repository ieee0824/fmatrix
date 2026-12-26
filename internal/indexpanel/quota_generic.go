//go:build (!armprobe || quotaprobe) && (purego || (!(arm64 && !armprobe) && !(arm && arm.6 && armprobe)))

package indexpanel

func quotaNative([]int8, []uint32) bool                   { return false }
func quotaFill(*uint32, *int8, *int8, int, int, int)      { panic("no quota kernel") }
func quotaRows(*int32, *int8, *uint32, *uint32, int, int) { panic("no quota kernel") }
func unrolled16(*int32, *int8, *byte, int)                { panic("no unrolled kernel") }
