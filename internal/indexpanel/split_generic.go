//go:build !armprobe && (purego || !arm64)

package indexpanel

func splitStrip(*uint32, *uint32, *int8, int, int)  { panic("no split strip") }
func sevenCompact(*int32, *byte, *uint32, int, int) { panic("no compact seven kernel") }
