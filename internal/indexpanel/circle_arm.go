//go:build arm.6 && armprobe && circleprobe && !purego

package indexpanel

func vectorCircle(dst []uint32, cols []byte) bool { return plainCircle(dst, cols) }

//go:noescape
func circleFill(out *uint32, ext *int8)
