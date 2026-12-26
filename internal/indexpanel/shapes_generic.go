//go:build !armprobe && (purego || !arm64)

package indexpanel

func shapeFill(*uint32, *int8, *uint16, *uint16, int, bool) { panic("no shape kernel") }
