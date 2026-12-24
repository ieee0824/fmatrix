//go:build arm.6 && !purego

package blockdot

import "unsafe"

//go:noescape
func scanMask(src *int8, n int) uint32

//go:noescape
func viewGroup(a *int8, right *uint32, mask uint32) int32

//go:noescape
func bytesGroup(a *int8, right *uint32, mask uint32) (sum int32, advance int)

//go:noescape
func signedGroup(a *uint32, right, bias *uint32, mask uint32) (sum int32, advance int)

func blockMask(src []int8) uint32 {
	n := len(src) / Width
	if n == 0 || uintptr(unsafe.Pointer(&src[0]))&3 != 0 {
		return portableMask(src)
	}
	mask := scanMask(&src[0], n)
	if len(src)%Width != 0 {
		mask |= portableMask(src[n*Width:]) >> n
	}
	return mask
}

func bitmapProduct(a *Bitmap, dst []int32, buf []uint32) {
	g, at := (a.blocks+31)/32, a.at
	pos := 0
	for i := range dst {
		var sum int32
		for j := range g {
			mask := a.masks[pos]
			pos++
			if mask == 0 {
				continue
			}
			right := &buf[1024*j]
			switch a.kind {
			case View8:
				sum += viewGroup(&a.raw[(i*a.blocks+j*32)*Width], right, mask)
			case Blocks8:
				v, n := bytesGroup(&a.raw[at], right, mask)
				sum += v
				at += n
			case Blocks4:
				v, n := signedGroup(&a.words[at], right, &buf[32*a.blocks+32*j], mask)
				sum += v
				at += n
			}
		}
		dst[i] = sum
	}
}
