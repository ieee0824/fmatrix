//go:build !armprobe && (purego || !arm64)

package indexpanel

func winSums(*uint32, *uint32)                   { panic("no window kernel") }
func winRows(*int32, *uint16, *uint32, int, int) { panic("no window kernel") }
