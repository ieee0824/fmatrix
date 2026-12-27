//go:build arm.6 && armprobe && statesprobe && !purego

package indexpanel

import "unsafe"

//go:noescape
func appendStateARM(w *uint32, b *int8, col, prog *byte, count int) int

//go:noescape
func byteStateARM(dst *int32, src *byte, first, second, third *uint32, m int)

//go:noescape
func bitStateARM(dst *int32, src *byte, first, second, third *uint32, m, xMask, yMask, zMask, x, y, width int)

func stateAppendNative(w []uint32, b []int8, cols, prog []byte) int {
	if uintptr(unsafe.Pointer(&b[0]))&3 != 0 {
		return stateAppendGo(w, b, cols, prog)
	}
	return appendStateARM(&w[0], &b[0], &cols[0], &prog[0], len(cols))
}

func stateRowsNative(dst []int32, w []uint32, rows []byte, d *stateLayout) int {
	if d.fields != 3 || d.rowBits == 0 || uintptr(unsafe.Pointer(&w[0]))&7 != 0 {
		return 0
	}
	m := len(dst) / 4
	a, b, c := &w[0], &w[2*d.base[1]], &w[2*d.base[2]]
	if d.rowBits == 24 {
		byteStateARM(&dst[0], &rows[0], a, b, c, m)
		return m
	}
	if len(rows) < 4 {
		return 0
	}
	stop := min(m, 1+(8*(len(rows)-3)-1)/d.rowBits)
	bitStateARM(&dst[0], &rows[0], a, b, c, stop, int(d.mask[0]), int(d.mask[1]), int(d.mask[2]), d.width[0], d.width[1], d.rowBits)
	return stop
}
