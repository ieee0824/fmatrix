//go:build (!arm.6 || purego) && (!armprobe || (shift48probe && trifoldprobe && lanesprobe && seamsprobe && passesprobe && signsprobe && tritprobe && code16probe && statesprobe))

package indexpanel

func (*SignChain48) nativeChain48([]int32, []int8, []uint32) bool { return false }
