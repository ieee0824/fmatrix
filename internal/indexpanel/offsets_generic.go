//go:build !armprobe && (purego || !arm64)

package indexpanel

func copyUpper(*uint32, *uint32)                           { panic("no offset copy") }
func strideRows(*int32, *uint32, *uint32, int, OffsetMode) { panic("no stride kernel") }
func rankRows(*int32, *byte, *uint32, int, bool)           { panic("no rank kernel") }
