//go:build !armprobe && (purego || !arm64)

package indexpanel

func fragmentFill(*uint32, *int8, *uint16, int, int, bool) { panic("no fragment kernel") }
