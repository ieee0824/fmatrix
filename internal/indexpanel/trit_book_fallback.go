//go:build !armprobe || (bookprobe && tritprobe && code16probe && statesprobe && (purego || !arm.6))

package indexpanel

func (*TritBook) nativeBook([]int32, []int8, []uint32) bool { return false }
