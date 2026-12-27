//go:build arm.6 && armprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && !purego

package indexpanel

import (
	"encoding/binary"
	"unsafe"
)

func (p *BitCutPlan) nativeSuffixes(dst []int32, b []int8, w []uint32) bool {
	if uintptr(unsafe.Pointer(&w[0]))&7 != 0 || uintptr(unsafe.Pointer(&b[0]))&3 != 0 {
		return false
	}
	ng, scratch := p.Groups(), 64*p.MaxWidth()
	tmp, table := w[:scratch:scratch], w[scratch:]
	pitch := int(binary.LittleEndian.Uint16(p.data[1:]))
	at := stripHeader + ng*4
	for i := range ng {
		j := stripHeader + 4*i
		width := (int(p.data[j]) + 7) / 8
		q, off := int(p.data[j+3])+1, int(p.data[j+2])
		var pack [8]uint32
		for h := range width {
			for d, g := range p.data[at : at+8] {
				pack[d] = *(*uint32)(unsafe.Pointer(&b[4*int(g)]))
			}
			twinAllARM(&tmp[h*64], (*int8)(unsafe.Pointer(&pack[0])), 4, 2)
			at += 8
		}
		start := &table[2*(i*pitch+off)]
		switch width {
		case 1, 2:
			twinJoinARM(start, &p.data[at], &tmp[0], q, width)
		case 3:
			trioJoinARM(start, &p.data[at], &tmp[0], q)
		default:
			wideJoinARM(start, &p.data[at], &tmp[0], q, width)
		}
		at += width * q
	}
	rows := p.data[at:]
	switch {
	case ng == 16:
		return pitchNative(dst, table, rows, 8*pitch)
	case ng == 8:
		return stripEightNative(dst, table, rows, 8*pitch)
	case ng > 8:
		twinScanARM(&dst[0], &rows[0], &table[0], p.m, 8*pitch, ng)
	default:
		trioShortARM(&dst[0], &rows[0], &table[0], p.m, 8*pitch, ng)
	}
	return true
}
