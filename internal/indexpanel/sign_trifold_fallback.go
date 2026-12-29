//go:build (!arm.6 || purego) && (!armprobe || (trifoldprobe && lanesprobe && seamsprobe && passesprobe && signsprobe && tritprobe && code16probe && statesprobe))

package indexpanel

func (*SignTrifold) nativeTrifold([]int32, []int8, []uint32) bool { return false }
