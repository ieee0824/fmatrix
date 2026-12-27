//go:build arm.6 && armprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && !purego

package indexpanel

import (
	"encoding/binary"
	"math/bits"
	"unsafe"
)

//go:noescape
func wideJoinARM(dst *uint32, masks *byte, tmp *uint32, q, width int)

func (p *WidePlan) nativeWide(dst []int32, b []int8, w []uint32) bool {
	if uintptr(unsafe.Pointer(&w[0]))&7 != 0 || uintptr(unsafe.Pointer(&b[0]))&3 != 0 {
		return false
	}
	ng, scratch := p.Groups(), 64*p.MaxWidth()
	tmp, table := w[:scratch:scratch], w[scratch:]
	pitch := int(binary.LittleEndian.Uint16(p.data[1:]))
	at := stripHeader + ng*4
	for i := range ng {
		j := stripHeader + 4*i
		mask := binary.LittleEndian.Uint16(p.data[j:])
		q, off := int(p.data[j+3])+1, int(p.data[j+2])
		width := 0
		for mask != 0 {
			g := bits.TrailingZeros16(mask)
			twinAllARM(&tmp[width*64], &b[32*g], 4, 2)
			mask &= mask - 1
			width++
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
