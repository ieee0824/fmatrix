//go:build !armprobe && (purego || !arm64)

package indexpanel

func pivotBlock(*uint32, *int8, *byte, int, *int8, int) { panic("no pivot kernel") }
