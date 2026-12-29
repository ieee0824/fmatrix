//go:build (!arm.6 || purego) && (!armprobe || (seamsprobe && passesprobe && signsprobe && tritprobe && code16probe && statesprobe))

package indexpanel

func (*SignSeams) nativeSeams([]int32, []int8, []uint32) bool { return false }
