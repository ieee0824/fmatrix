//go:build arm.6 && !purego

package blockdot

import "unsafe"

//go:noescape
func packRuns(src *int8, dst *uint32, groups int) uint32

//go:noescape
func rightSum(src *int8, dst *uint32, groups int) int32

//go:noescape
func rightPlain(src *int8, dst *uint32, groups int)

//go:noescape
func uniformRow(a *uint32, right *uint32, blocks int, correction int32) int32

//go:noescape
func naturalRow(a *int8, right *uint32, blocks int) int32

func packSigned(dst []uint32, src []int8) bool {
	n := len(src) / 16
	if n != 0 && uintptr(unsafe.Pointer(&src[0]))&3 == 0 {
		if packRuns(&src[0], &dst[0], n)&0xf0f0f0f0 != 0 {
			return false
		}
		dst, src = dst[2*n:], src[16*n:]
	}
	return signedTail(dst, src)
}

func uniformRight(dst []uint32, src []int8, withSum bool) int32 {
	n := len(src) / 8
	var s int32
	if n != 0 && uintptr(unsafe.Pointer(&src[0]))&3 == 0 {
		if withSum {
			s = rightSum(&src[0], &dst[0], n)
		} else {
			rightPlain(&src[0], &dst[0], n)
		}
		dst, src = dst[4*n:], src[8*n:]
	}
	return s + uniformRightTail(dst, src)
}

func uniformProduct(a *Uniform, dst []int32, buf []uint32) {
	if a.raw != nil {
		for i := range dst {
			dst[i] = naturalRow(&a.raw[i*a.blocks*Width], &buf[0], a.blocks)
		}
		return
	}
	bias := int32(buf[a.blocks*32])
	for i := range dst {
		dst[i] = uniformRow(&a.words[a.at+i*a.blocks*8], &buf[0], a.blocks, bias)
	}
}
