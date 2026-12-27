//go:build !armprobe && (purego || !arm64)

package indexpanel

func usedJoin(*uint32, *uint16, *uint32, *uint32, int) { panic("no native half-table join") }
