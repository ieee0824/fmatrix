//go:build arm.6 && armprobe && jointprobe && !purego

package indexpanel

import "unsafe"

//go:noescape
func jointBuildARM(out *uint32, b *int8, prog *byte, size, h int)

//go:noescape
func jointByteARM(dst *int32, src *byte, x, y *uint32, m int)

//go:noescape
func jointRingARM(dst *int32, src *byte, x *uint32, m, width, q, mask int)

func jointBuildNative(work []uint32, b []int8, prog []byte, h int) bool {
	if !quotaNative(b, work) {
		return false
	}
	jointBuildARM(&work[0], &b[0], &prog[0], len(prog), h)
	return true
}

func jointScanNative(dst []int32, w []uint32, rows []byte, width, offset int) int {
	m := len(dst) / 4
	if uintptr(unsafe.Pointer(&w[0]))&7 != 0 {
		return 0
	}
	if width == 16 {
		jointByteARM(&dst[0], &rows[0], &w[0], &w[offset*2], m)
		return m
	}
	// Only read the three bytes of a field when the entire window
	// belongs to the row stream. Go handles the last one or two bytes.
	if len(rows) < 3 {
		return 0
	}
	stop := min(m, 1+(8*(len(rows)-2)-1)/width)
	q := (width + 1) / 2
	jointRingARM(&dst[0], &rows[0], &w[0], stop, width, q, (1<<q)-1)
	return stop
}
