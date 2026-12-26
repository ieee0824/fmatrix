//go:build !armprobe && (purego || !arm64)

package indexpanel

func vectorCircle(dst []uint32, cols []byte) bool { return plainCircle(dst, cols) }
func circleFill(*uint32, *int8)                   { panic("no circle kernel") }
