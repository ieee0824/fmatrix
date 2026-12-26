//go:build !armprobe && (purego || !arm64)

package indexpanel

func zipRows(*int32, *uint32, *uint32, *uint64, int, bool) { panic("no zip kernel") }
