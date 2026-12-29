//go:build (!arm.6 || purego) && (!armprobe || (bytepassesprobe && lanesprobe && seamsprobe && passesprobe && signsprobe && tritprobe && code16probe && statesprobe))

package indexpanel

func (*SignOctets) nativeOctets([]int32, []int8, []uint32) bool { return false }
