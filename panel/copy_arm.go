//go:build arm.6 && !purego

package panel

import "unsafe"

//go:noescape
func gatherBytes(out, src *int8, stride, width, rows int)

//go:noescape
func scatterWords(dst, src *int32, step, width, rows int)

func gather(out, src []int8, stride, width int) {
	if uintptr(unsafe.Pointer(&out[0]))&3 != 0 {
		portableGather(out, src, stride, width)
		return
	}
	gatherBytes(&out[0], &src[0], stride, width, len(out)/4)
}
func scatter(dst, src []int32, stride, width int) {
	scatterWords(&dst[0], &src[0], 4*stride, width, len(src)/4)
}
