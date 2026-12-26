//go:build arm.6 && armprobe && widthprobe && !purego

package indexpanel

import "unsafe"

//go:noescape
func widthRows(dst *int32, data *byte, w *uint32, blocks, variant int, auxiliary unsafe.Pointer)

func widthScan(h *Holes, dst []int32, w []uint32, variant, block int, aux unsafe.Pointer) int {
	if h.six || h.m < block || uintptr(unsafe.Pointer(&h.data[0]))&3 != 0 {
		return 0
	}
	n := h.m / block
	widthRows(&dst[0], &h.data[0], &w[0], n, variant, aux)
	return n * block
}

func (p *TightHoles) tightNative(dst []int32, w []uint32, _ int64) int {
	switch p.width {
	case 17:
		return widthScan(&p.h, dst, w, 17, 32, unsafe.Pointer(&orbitWords[0]))
	case 18:
		return widthScan(&p.h, dst, w, 18, 16, nil)
	case 19:
		return widthScan(&p.h, dst, w, 19, 32, nil)
	case 20:
		return widthScan(&p.h, dst, w, 20, 8, nil)
	default:
		return widthScan(&p.h, dst, w, 24, 8, nil)
	}
}

func (p *LookupHoles) scan(dst []int32, w []uint32, _ int64) int {
	if p.blocks {
		return widthScan(&p.h, dst, w, 5, 32, unsafe.Pointer(&blockSecond[0]))
	}
	return widthScan(&p.h, dst, w, 3, 32, unsafe.Pointer(&lookupSecond[0]))
}

func (p *ScaledHoles) scan(dst []int32, w []uint32, _ int64) int {
	variant := 7
	if p.fast {
		variant = 6
	}
	return widthScan(&p.h, dst, w, variant, 32, unsafe.Pointer(&p.desc[0]))
}
