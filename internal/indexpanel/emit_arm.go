//go:build arm.6 && armprobe && emitprobe && reclaimprobe && pairs512probe && arborprobe && !purego

package indexpanel

import (
	"encoding/binary"
	"unsafe"
)

func (p *Emit) emitNative(dst []int32, b []int8, w []uint32) bool {
	if uintptr(unsafe.Pointer(&w[0]))&7 != 0 || uintptr(unsafe.Pointer(&b[0]))&3 != 0 || uintptr(unsafe.Pointer(&p.data[0]))&3 != 0 {
		return false
	}
	d := int(binary.LittleEndian.Uint16(p.data))
	base := &w[2]
	arborCenterARM(base, &w[0], &b[0], &p.data[2])
	if d > 0 {
		arborPairsARM(base, &w[258], &p.data[18], d)
	}
	lo, hi := p.start, len(p.data)-2
	for s := binary.LittleEndian.Uint16(p.data[hi:]); s > 0; s-- {
		hi -= 2
		n, g := int(p.data[hi+1]), int(p.data[hi])
		lo = (lo + 3) &^ 3
		if n > 0 {
			reclaimTableARM(&w[0], &p.data[lo], n)
			lo += (3*n + 3) &^ 3
		}
		var a, h int
		if p.half {
			a, h = emitHalfARM(&dst[0], &p.data[lo], &w[0], hi-lo, g)
		} else {
			a, h = emitFourARM(&dst[0], &p.data[lo], &w[0], hi-lo, g)
		}
		lo += a
		hi -= h
	}
	if lo != hi {
		panic("emit ARM framing")
	}
	return true
}
