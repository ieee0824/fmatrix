//go:build arm.6 && armprobe && reclaimprobe && pairs512probe && arborprobe && !purego

package indexpanel

import (
	"encoding/binary"
	"unsafe"
)

func (p *Reclaim) reclaimNative(dst []int32, b []int8, w []uint32) bool {
	if uintptr(unsafe.Pointer(&w[0]))&7 != 0 || uintptr(unsafe.Pointer(&b[0]))&3 != 0 || uintptr(unsafe.Pointer(&p.data[0]))&3 != 0 {
		return false
	}
	d := int(binary.LittleEndian.Uint16(p.data))
	base := &w[2]
	arborCenterARM(base, &w[0], &b[0], &p.data[2])
	if d > 0 {
		arborPairsARM(base, &w[258], &p.data[18], min(d, 127))
	}
	if d > 127 {
		reclaimTableARM(&w[0], &p.data[272], d-127)
	}
	codes := p.data[p.start:]
	switch p.mode {
	case PairsFour:
		pairsFourARM(&dst[0], &codes[0], &w[0], len(codes))
	case PairsOld3:
		pairsTripleARM(&dst[0], &codes[0], &w[0], len(codes))
	case PairsOldTop:
		pairsTopARM(&dst[0], &codes[0], &w[0], len(codes))
	case pairsFourTop:
		pairsFourTopARM(&dst[0], &codes[0], &w[0], len(codes))
	default:
		return false
	}
	return true
}
