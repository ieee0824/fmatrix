//go:build !armprobe || (passesprobe && signsprobe && tritprobe && code16probe && statesprobe)

package indexpanel

func (*SignPasses) nativePasses([]int32, []int8, []uint32) bool { return false }
