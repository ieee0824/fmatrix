//go:build !armprobe && !purego

package indexpanel

import "unsafe"

// The corner map is shared by every plan. It is 256 bytes of byte
// pairs, contains no B values and lives outside the per-plan scratch.
var codeAddresses = func() (v [128]uint16) {
	for j := range v {
		x, y := codeCorner(j)
		v[j] = uint16(x | y<<8)
	}
	return
}()

//go:noescape
func codeDirectAsm(dst *int32, rows *byte, src *uint32, count, wide int)

//go:noescape
func codeExpandAsm(out *uint32, b *int8)

//go:noescape
func codeTriplesAsm(out *uint32, b *int8, n int)

//go:noescape
func codeNearTriplesAsm(out *uint32, b *int8, n int)

//go:noescape
func codeNearAsm(dst *int32, rows *byte, work *uint32, count int, masks *uint64, prefix *byte)

//go:noescape
func codeRawAsm(dst *int32, rows *byte, work *uint32, count int, corner *uint16)

//go:noescape
func codeLinearAsm(dst *int32, rows *byte, work *uint32, count int, corner *uint16)

//go:noescape
func codeOrderAsm(dst *int32, rows *byte, work *uint32, count int)

//go:noescape
func codeFlagAsm(dst *int32, rows *byte, work *uint32, count int, flags *byte, bits int)

func codeDirectNative(dst []int32, b []int8, w []uint32, rows []byte, mode CodeMode) bool {
	wide := 0
	if mode == CodeFlat {
		buf := unsafe.Slice((*int8)(unsafe.Pointer(&w[0])), 516)
		copy(buf, b)
		w[128] = 0
	} else {
		wide = 1
		codeExpandAsm(&w[0], &b[0])
		w[256], w[257] = 0, 0
	}
	codeDirectAsm(&dst[0], &rows[0], &w[0], len(dst)/4, wide)
	return true
}

func codeBuildNative(w []uint32, b []int8, mode CodeMode) bool {
	if mode == Code16Near {
		codeNearTriplesAsm(&w[0], &b[24], 40)
		codeTriplesAsm(&w[480], &b[0], 1)
		codeNearTriplesAsm(&w[500], &b[12], 1)
		codeNearFinish(w, b)
		return true
	}
	if mode == Code16Linear {
		return false
	}
	codeTriplesAsm(&w[0], &b[24], 40)
	codeTriplesAsm(&w[480], &b[0], 1)
	codeTriplesAsm(&w[494], &b[12], 1)
	codeFinish(w, b, false)
	return true
}

func codeScanNative(dst []int32, w []uint32, rows []byte, mode CodeMode) int {
	m := len(dst) / 4
	switch mode {
	case Code16:
		codeRawAsm(&dst[0], &rows[0], &w[0], m, &codeAddresses[0])
	case Code16Linear:
		codeLinearAsm(&dst[0], &rows[0], &w[0], m, &codeAddresses[0])
	case Code16Near:
		codeNearAsm(&dst[0], &rows[0], &w[0], m, &codeNearMasks[0], &codeNearPrefix[0])
	case Code16Side:
		codeOrderAsm(&dst[0], &rows[0], &w[0], m)
	case Code17, Code18, Code24:
		width := 1
		if mode == Code18 {
			width = 2
		}
		if mode == Code24 {
			width = 8
		}
		codeFlagAsm(&dst[0], &rows[0], &w[0], m, &rows[2*m], width)
	default:
		return 0
	}
	return m
}

//go:noescape
func codeSlotsAsm(dst *int32, rows *byte, work *uint32, m, d int)

func codeSlotsNative(dst []int32, b []int8, w []uint32, rows []byte, d int) bool {
	if d == 5 {
		return codeDirectNative(dst, b, w, rows, CodeWide)
	}
	codeExpandAsm(&w[0], &b[0])
	w[256], w[257] = 0, 0
	codeSlotsAsm(&dst[0], &rows[0], &w[0], len(dst)/4, d)
	return true
}
