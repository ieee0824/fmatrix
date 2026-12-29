//go:build arm.6 && armprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && panel32probe && octetprobe && pairvoteprobe && splitvoteprobe && jumpprobe && affineprobe && shortenprobe && duoprobe && regscanprobe && slotsprobe && relayprobe && bundleprobe && nineprobe && gapprobe && !purego

package indexpanel

import (
	"encoding/binary"
	"unsafe"
)

func (p *GapPlan) gapNative(dst []int32, b []int8, w []uint32) bool {
	d := p.relay.data
	if uintptr(unsafe.Pointer(&w[0]))&7 != 0 || uintptr(unsafe.Pointer(&b[0]))&3 != 0 || uintptr(unsafe.Pointer(&d[0]))&3 != 0 {
		return false
	}
	n := 1 + int(d[0]&15)
	origin, first, span := gapBases(d)
	split := 64 * (1 + int(d[0]>>4))
	tmp, table := w[2*origin:2*origin+split:2*origin+split], w
	donor := len(table)/2 - int(binary.LittleEndian.Uint16(d[6:]))
	at := relayHeader + n*relayMeta
	for i := range n {
		j := relayHeader + i*relayMeta
		width, q := (int(d[j])+7)/8, int(d[j+1])+1
		pos := ninePos(d, i)
		var pack [8]uint32
		for h := range width {
			for t, x := range d[at : at+8] {
				pack[t] = *(*uint32)(unsafe.Pointer(&b[4*int(x)]))
			}
			twinAllARM(&tmp[h*64], (*int8)(unsafe.Pointer(&pack[0])), 4, 2)
			at += 8
		}
		start := &table[2*pos]
		switch width {
		case 1, 2:
			twinJoinARM(start, &d[at], &tmp[0], q, width)
		case 3:
			trioJoinARM(start, &d[at], &tmp[0], q)
		default:
			wideJoinARM(start, &d[at], &tmp[0], q, width)
		}
		at += width * q
	}
	at = (at + 1) &^ 1
	if n > 9 {
		for j := range 9 {
			h := relayHeader + relayMeta*j
			added := int(d[h+3])
			if added == 0 {
				continue
			}
			base := ninePos(d, j)
			end := base + int(d[h+1]) + 1
			relayPairsARM(&table[2*base], &table[2*donor], &d[at], added, 0, &table[2*end])
			at += 2 * added
		}
	}
	at = (at + 3) &^ 3
	m := p.relay.m
	ninePipeARM(&dst[0], &d[at], &table[2*first], gapPitch(span))
	at += 12 * m
	if at < len(d) {
		relayFixARM(&dst[0], &d[(at+1)&^1], &table[2*donor], (m+255)/256)
	}
	return true
}
