//go:build (!arm.6 || purego) && (!armprobe || (signmirrorprobe && bytepassesprobe && lanesprobe && seamsprobe && passesprobe && signsprobe && tritprobe && code16probe && statesprobe))

package indexpanel

func (*SignMirror) nativeMirror([]int32, []int8, []uint32) bool { return false }
