//go:build arm.6 && armprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && !purego

package indexpanel

import (
	"encoding/binary"
	"unsafe"
)

//go:noescape
func twinAllARM(w *uint32, b *int8, width, ng int)

//go:noescape
func twinJoinARM(dst *uint32, masks *byte, tmp *uint32, n, size int)

//go:noescape
func twinScanARM(dst *int32, rows *byte, w *uint32, m, pitchB, ng int)

func (p *TwinPlan) nativeTwins(dst []int32, b []int8, w []uint32) bool {
	if uintptr(unsafe.Pointer(&w[0]))&7 != 0 || uintptr(unsafe.Pointer(&b[0]))&3 != 0 {
		return false
	}
	ng := p.Groups()
	if p.full != nil {
		twinAllARM(&w[0], &b[0], p.full.width, ng)
		return cutLUTNative(dst, w, p.full.rows, p.full.width)
	}
	step := int(binary.LittleEndian.Uint16(p.data[1:]))
	at := stripHeader + 3*ng
	tmp, work := w[:p.scratch():p.scratch()], w[p.scratch():]
	for j := range ng {
		pos := stripHeader + 3*j
		v, off, n := p.data[pos], int(p.data[pos+1]), 1+int(p.data[pos+2])
		g, h := int(v&15), int(v>>4)
		size := 1
		twinAllARM(&tmp[0], &b[32*g], 4, 2)
		if g != h {
			size = 2
			twinAllARM(&tmp[64], &b[32*h], 4, 2)
		}
		twinJoinARM(&work[2*(j*step+off)], &p.data[at], &tmp[0], n, size)
		at += n * size
	}
	rows := p.data[at:]
	if ng == 8 {
		return stripEightNative(dst, work, rows, 8*step)
	}
	if ng == 16 {
		return pitchNative(dst, work, rows, 8*step)
	}
	twinScanARM(&dst[0], &rows[0], &work[0], p.m, 8*step, ng)
	return true
}
