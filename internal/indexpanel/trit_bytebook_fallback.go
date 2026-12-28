//go:build !armprobe || (bytebookprobe && bookprobe && tritprobe && code16probe && statesprobe && (purego || !arm.6))

package indexpanel

func (*TritByteBook) nativeByteBook([]int32, []int8, []uint32) bool { return false }
