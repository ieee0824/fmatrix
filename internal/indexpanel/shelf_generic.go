//go:build (purego || (!arm64 && !(arm && arm.6))) && (!armprobe || shelfprobe)

package indexpanel

func (*ShelfPlan) nativeShelf([]int32, []int8, []uint32) bool { return false }
