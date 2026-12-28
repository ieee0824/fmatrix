//go:build arm.6 && armprobe && pairs512probe && arborprobe && !purego

package indexpanel

import (
	"encoding/binary"
	"unsafe"
)

func (p *Pairs512) pairsNative(dst []int32, b []int8, w []uint32) bool {
	if uintptr(unsafe.Pointer(&w[0]))&7 != 0 || uintptr(unsafe.Pointer(&b[0]))&3 != 0 || uintptr(unsafe.Pointer(&p.data[0]))&3 != 0 {
		return false
	}
	d := int(binary.LittleEndian.Uint16(p.data))
	base := &w[2]
	arborCenterARM(base, &w[0], &b[0], &p.data[2])
	if d > 0 {
		arborPairsARM(base, &w[258], &p.data[18], d)
	}
	x := p.data[p.start:]
	switch p.mode {
	case PairsFour:
		pairsFourARM(&dst[0], &x[0], &w[0], len(x))
	case PairsSerial:
		pairsSerialARM(&dst[0], &x[0], &w[0], len(x))
	case PairsHalf:
		pairsHalfARM(&dst[0], &x[0], &w[0], len(x))
	case PairsJoin:
		pairsJoinARM(&dst[0], &x[0], &w[0], len(x))
	case PairsSave:
		pairsSaveARM(&dst[0], &x[0], &w[0], len(x))
	case PairsOldTop, PairsTop, PairsBatch:
		pairsTopARM(&dst[0], &x[0], &w[0], len(x))
	default:
		pairsTripleARM(&dst[0], &x[0], &w[0], len(x))
	}
	return true
}
