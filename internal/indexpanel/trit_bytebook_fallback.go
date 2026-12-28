//go:build (purego || !arm.6) && (!armprobe || bytebookprobe && bookprobe && tritprobe && code16probe && statesprobe)

package indexpanel

func (*TritByteBook) nativeByteBook([]int32, []int8, []uint32) bool { return false }
