//go:build (!armprobe || (colexprobe && pascalprobe)) && (!arm || !arm.6 || purego)

package indexpanel

func (*PascalPlan) nativePascal([]int32, []int8, []uint32) bool { return false }
