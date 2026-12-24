//go:build arm.6 && !purego

package blockdot

import "unsafe"

//go:noescape
func formPairs(x, y *int8, dst *uint32, n int)

//go:noescape
func dotNear(buf, items *uint32, n int) int32

func nearPairs(x, y []int8, dst []uint32) {
	n := len(x) / 8
	if n != 0 {
		formPairs(&x[0], &y[0], &dst[0], n)
	}
	scalarPairs(x[8*n:], y[8*n:], dst[8*n:])
}

func nearRow(items, buf []uint32) int32 {
	if len(items) == 0 {
		return 0
	}
	return dotNear(&buf[0], &items[0], len(items))
}

//go:noescape
func countClose(src *int8, n, radius int) int

//go:noescape
func emitClose(dst *uint32, src *int8, n, radius int) int

func alignedClose(src []int8) bool {
	return len(src) >= 4 && len(src)%4 == 0 && uintptr(unsafe.Pointer(&src[0]))&3 == 0
}

func nearCount(src []int8, r int) int {
	if alignedClose(src) {
		return countClose(&src[0], len(src), r)
	}
	return portableNearCount(src, r)
}

//go:noescape
func emitClosePanel(dst *uint32, src *int8, n, radius int) int

func nearEmit(dst []uint32, src []int8, r int, shift uint) {
	if alignedClose(src) && len(dst) > 0 {
		var n int
		if shift == panelPairShift {
			n = emitClosePanel(&dst[0], &src[0], len(src), r)
		} else {
			n = emitClose(&dst[0], &src[0], len(src), r)
		}
		if n != len(dst) {
			panic("blockdot: inconsistent near count")
		}
		return
	}
	portableNearEmit(dst, src, r, shift)
}
