//go:build arm.6 && !purego

package blockdot

import "unsafe"

//go:noescape
func count32(src *int8, groups int) int

//go:noescape
func emit8(dst *uint32, src *int8, groups int) int

//go:noescape
func dotCSR(x *int8, row *uint32, n int) int32

func countNonzero(src []int8) int {
	before := int(-uintptr(unsafe.Pointer(&src[0])) & 3)
	if len(src) < before+32 {
		return scalarNonzero(src)
	}
	n := (len(src) - before) / 32
	return scalarNonzero(src[:before]) + count32(&src[before], n) + scalarNonzero(src[before+32*n:])
}

//go:noescape
func emit8Panel(dst *uint32, src *int8, groups int) int

func emitCSR(dst []uint32, src []int8, shift uint) int {
	n := len(src) / 8
	at := 0
	if n != 0 {
		if shift == panelCSRShift {
			at = emit8Panel(&dst[0], &src[0], n)
		} else {
			at = emit8(&dst[0], &src[0], n)
		}
	}
	return at + scalarEmit(dst[at:], src[8*n:], 8*n, shift)
}

func csrRow(row []uint32, x []int8) int32 {
	if len(row) == 0 {
		return 0
	}
	return dotCSR(&x[0], &row[0], len(row))
}
