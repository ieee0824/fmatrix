//go:build arm.6 && armprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && !purego

package indexpanel

import (
	"encoding/binary"
	"unsafe"
)

//go:noescape
func trioJoinARM(dst *uint32, masks *byte, tmp *uint32, q int)

//go:noescape
func trioShortARM(dst *int32, rows *byte, w *uint32, m, pitchB, ng int)

//go:noescape
func trioFull64ARM(dst *int32, rows *byte, w *uint32, m, width int)

func (p *TrioPlan) nativeTrios(dst []int32, b []int8, w []uint32) bool {
	if uintptr(unsafe.Pointer(&w[0]))&7 != 0 || uintptr(unsafe.Pointer(&b[0]))&3 != 0 {
		return false
	}
	ng := p.Groups()
	if p.full != nil {
		if p.k != 64 && p.k != 128 {
			return false
		}
		twinAllARM(&w[0], &b[0], p.full.width, ng)
		if p.k == 128 {
			return cutLUTNative(dst, w, p.full.rows, p.full.width)
		}
		trioFull64ARM(&dst[0], &p.full.rows[0], &w[0], p.m, p.full.width)
		return true
	}
	pitch := int(binary.LittleEndian.Uint16(p.data[1:]))
	at := stripHeader + 4*ng
	tmp, table := w[:p.scratch():p.scratch()], w[p.scratch():]
	for i := range ng {
		j := stripHeader + 4*i
		ids := int(binary.LittleEndian.Uint16(p.data[j:]))
		count, off, q := ids>>12, int(p.data[j+2]), 1+int(p.data[j+3])
		for h := range count {
			group := (ids >> (4 * h)) & 15
			twinAllARM(&tmp[64*h], &b[32*group], 4, 2)
		}
		start := &table[2*(i*pitch+off)]
		if count == 3 {
			trioJoinARM(start, &p.data[at], &tmp[0], q)
		} else {
			twinJoinARM(start, &p.data[at], &tmp[0], q, count)
		}
		at += count * q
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
