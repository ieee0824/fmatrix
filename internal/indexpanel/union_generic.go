//go:build !armprobe && (purego || !arm64)

package indexpanel

func unionRows(*int32, *uint32, *uint32, int, int) { panic("no union kernel") }
