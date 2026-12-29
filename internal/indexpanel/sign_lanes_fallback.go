//go:build (!arm.6 || purego) && (!armprobe || (lanesprobe && seamsprobe && passesprobe && signsprobe && tritprobe && code16probe && statesprobe))

package indexpanel

func nativeSignLanes(dst []byte, a []int8, m, layout int) (bool, bool) { return false, false }
