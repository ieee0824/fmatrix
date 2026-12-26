//go:build !armprobe && (purego || !arm64)

package indexpanel

func bandFill(*uint32, *int8, *byte, int) { panic("no band kernel") }
