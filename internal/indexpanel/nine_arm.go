//go:build arm.6 && armprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && panel32probe && octetprobe && pairvoteprobe && splitvoteprobe && jumpprobe && affineprobe && shortenprobe && duoprobe && regscanprobe && slotsprobe && relayprobe && bundleprobe && nineprobe && !purego

package indexpanel

import (
	"encoding/binary"
	"unsafe"
)

//go:noescape
func nineShiftARM(w *uint32, n int, lo, hi uint32)

//go:noescape
func nineTripleARM(dst *int32, rows *byte, w *uint32, pitchB int)

//go:noescape
func nineDoubleARM(dst *int32, rows *byte, w *uint32, pitchB int)

//go:noescape
func ninePipeARM(dst *int32, rows *byte, w *uint32, pitchB int)

//go:noescape
func ninePivotARM(dst *int32, rows *byte, w, bases *uint32, m int)

func (p *NinePlan) nineNative(dst []int32, b []int8, w []uint32) bool {
	d := p.relay.data
	if uintptr(unsafe.Pointer(&w[0]))&7 != 0 || uintptr(unsafe.Pointer(&b[0]))&3 != 0 || uintptr(unsafe.Pointer(&d[0]))&3 != 0 {
		return false
	}
	n := 1 + int(d[0]&15)
	pitch := int(binary.LittleEndian.Uint16(d[2:]))
	split := 64 * (1 + int(d[0]>>4))
	tmp, table := w[:split:split], w[split:]
	donor := len(table)/2 - int(binary.LittleEndian.Uint16(d[6:]))
	at := relayHeader + n*relayMeta
	var carry uint64
	var changed bool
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
		shared := p.mode >= NineMirror && i < 8 && i&1 != 0 && d[j+2] != 0
		if p.mode == NineSeed {
			if shared {
				delta := roundAdd(roundEntry(table, ninePos(d, i-1)), affineNeg(nineSum(tmp, d[at:at+width])), false)
				changed = true
				carry = roundAdd(carry, affineNeg(delta), false)
				nineShiftARM(&tmp[0], 16, uint32(delta), uint32(delta>>32))
			} else if i == 8 && changed {
				nineShiftARM(&tmp[0], 16, uint32(carry), uint32(carry>>32))
			}
		}
		switch width {
		case 1, 2:
			twinJoinARM(start, &d[at], &tmp[0], q, width)
		case 3:
			trioJoinARM(start, &d[at], &tmp[0], q)
		default:
			wideJoinARM(start, &d[at], &tmp[0], q, width)
		}
		at += width * q
		if p.mode == NineMirror {
			if shared {
				delta := roundAdd(roundEntry(table, ninePos(d, i-1)), affineNeg(roundEntry(table, pos)), false)
				changed = true
				carry = roundAdd(carry, affineNeg(delta), false)
				nineShiftARM(start, q, uint32(delta), uint32(delta>>32))
			} else if i == 8 && changed {
				nineShiftARM(start, q, uint32(carry), uint32(carry>>32))
			}
		}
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
	switch p.mode {
	case NineOrdinary:
		relayScan(dst, d[at:], table, m, 8*pitch, 9)
	case NineTriple:
		nineTripleARM(&dst[0], &d[at], &table[0], 8*pitch)
	case NineDouble:
		nineDoubleARM(&dst[0], &d[at], &table[0], 8*pitch)
	case NinePipe:
		ninePipeARM(&dst[0], &d[at], &table[0], 8*pitch)
	default:
		var offsets [4]uint32
		for j := range 4 {
			offsets[j] = uint32(nineBase(d, j*2) * 8)
		}
		ninePivotARM(&dst[0], &d[at], &table[0], &offsets[0], m)
	}
	at += p.stride() * m
	if at < len(d) {
		relayFixARM(&dst[0], &d[(at+1)&^1], &table[2*donor], (m+255)/256)
	}
	return true
}
