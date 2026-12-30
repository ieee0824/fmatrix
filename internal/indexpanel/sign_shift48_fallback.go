//go:build (!arm.6 || purego) && (!armprobe || (shift48probe && trifoldprobe && lanesprobe && seamsprobe && passesprobe && signsprobe && tritprobe && code16probe && statesprobe))

package indexpanel

func (*SignShift48) nativeShift48([]int32, []int8, []uint32) bool { return false }

func nativeShift48Pack([]byte, []int8, int) (bool, bool) { return false, false }
