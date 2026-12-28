//go:build arm.6 && !purego && (!armprobe || tritprobe && code16probe && statesprobe)

package indexpanel

import (
	"encoding/binary"
	"unsafe"
)

func (p *Trit) tritNative(dst []int32, b []int8, w []uint32) bool {
	if uintptr(unsafe.Pointer(&b[0]))&3 != 0 || uintptr(unsafe.Pointer(&p.data[0]))&1 != 0 {
		return false
	}
	if p.mode == TritRaw {
		tritRawARM(&dst[0], &b[0], &p.data[0], p.m)
		return true
	}
	if uintptr(unsafe.Pointer(&w[0]))&7 != 0 {
		return false
	}
	tritTableARM(&w[0], &b[0], p.table())
	switch p.mode {
	case TritSplit:
		tritSplitARM(&dst[0], &p.data[0], &w[0], len(p.data), p.m)
	case TritHalf, TritWide:
		tritHalfARM(&dst[0], &p.data[0], &w[0], len(p.data), p.m)
	case TritRefZero, TritPrev, TritRef2, TritRef4:
		tritRefARM(&dst[0], &p.data[0], &w[0], len(p.data), p.m)
	default:
		tritRouteARM(&dst[0], &p.data[2], &w[0], len(p.data)-2, int(binary.LittleEndian.Uint16(p.data)))
	}
	return true
}
