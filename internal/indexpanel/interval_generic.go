//go:build !armprobe && (purego || !arm64)

package indexpanel

func overlapFill(*uint32, *int8, *uint16, int, bool) { panic("no overlapping tile kernel") }
