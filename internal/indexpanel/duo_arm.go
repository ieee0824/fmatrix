//go:build arm.6 && armprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && duoprobe && !purego

package indexpanel

import (
	"encoding/binary"
	"unsafe"
)

//go:noescape
func duoTwoARM(dst *int32, rows *byte, w *uint32, m, pitchB, mode int)

//go:noescape
func duoFourARM(dst *int32, rows *byte, w *uint32, m, pitchB, mode int)

func (q *DuoPlan) duoProduct(dst []int32, b []int8, w []uint32) error {
	if uintptr(unsafe.Pointer(&w[0]))&7 != 0 || uintptr(unsafe.Pointer(&b[0]))&3 != 0 {
		return ErrShape
	}
	p := &q.cuts
	// All six modes build the RHS here. Mirror nativeSuffixes' table
	// construction so its previous instruction-count baseline stays frozen.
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
	if q.mode >= DuoPad && uintptr(unsafe.Pointer(&rows[0]))&3 != 0 {
		return ErrShape
	}
	switch {
	case q.mode == DuoBase:
		trioShortARM(&dst[0], &rows[0], &table[0], p.m, 8*pitch, ng)
	case ng == 2:
		duoTwoARM(&dst[0], &rows[0], &table[0], p.m, 8*pitch, int(q.mode))
	case ng == 4:
		duoFourARM(&dst[0], &rows[0], &table[0], p.m, 8*pitch, int(q.mode))
	default:
		return ErrShape
	}
	return nil
}
