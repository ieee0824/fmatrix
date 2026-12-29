//go:build arm.6 && armprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && panel32probe && octetprobe && pairvoteprobe && splitvoteprobe && jumpprobe && affineprobe && shortenprobe && duoprobe && regscanprobe && slotsprobe && relayprobe && !purego

package indexpanel

import (
	"encoding/binary"
	"unsafe"
)

//go:noescape
func relayPairsARM(base, donor *uint32, pairs *byte, added, replaced int, end *uint32)

//go:noescape
func relayFixARM(dst *int32, fix *byte, donor *uint32, tiles int)

func (p *RelayPlan) relayNative(dst []int32, b []int8, w []uint32) bool {
	d := p.data
	if uintptr(unsafe.Pointer(&w[0]))&7 != 0 || uintptr(unsafe.Pointer(&b[0]))&3 != 0 || uintptr(unsafe.Pointer(&d[0]))&3 != 0 {
		return false
	}
	n, g := 1+int(d[0]&15), p.Groups()
	pitch := int(binary.LittleEndian.Uint16(d[2:]))
	split := 64 * (1 + int(d[0]>>4))
	tmp, table := w[:split:split], w[split:]
	donor := len(table)/2 - int(binary.LittleEndian.Uint16(d[6:]))
	at := relayHeader + n*relayMeta
	for i := range n {
		j := relayHeader + i*relayMeta
		width, q := (int(d[j])+7)/8, int(d[j+1])+1
		pos := i*pitch + int(d[j+2])
		if i == g {
			pos = donor
		}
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
	if g < n {
		for j := range g {
			h := relayHeader + relayMeta*j
			added, replaced := int(d[h+3]), int(binary.LittleEndian.Uint16(d[h+4:]))
			if added+replaced == 0 {
				continue
			}
			base := j*pitch + int(d[h+2])
			end := base + int(d[h+1]) + 1
			// Even when added==0, end cannot point past the donor.
			relayPairsARM(&table[2*base], &table[2*donor], &d[at], added, replaced, &table[2*end])
			at += 2 * (added + replaced)
		}
	}
	at = (at + 3) &^ 3
	relayScan(dst, d[at:], table, p.m, 8*pitch, g)
	at += p.m * g
	if at < len(d) {
		relayFixARM(&dst[0], &d[(at+1)&^1], &table[2*donor], (p.m+255)/256)
	}
	return true
}

// All policies share this dispatch. In the range covered by the
// order-only experiment use the address-aware schedule. Other
// group counts retain the aligned word kernels from regscan.
func relayScan(dst []int32, rows []byte, table []uint32, m, pitchB, g int) {
	switch g {
	case 2:
		duoTwoARM(&dst[0], &rows[0], &table[0], m, pitchB, int(DuoEarly))
		return
	case 4:
		duoFourARM(&dst[0], &rows[0], &table[0], m, pitchB, int(DuoEarly))
		return
	}
	span := 4
	if g&1 == 0 {
		span = 2
	}
	if g&3 == 0 {
		span = 1
	}
	count := m / span * span
	if count > 0 {
		if g >= 3 && g <= 10 {
			slotWordARM(&dst[0], &rows[0], &table[0], count, pitchB, g, 2)
		} else {
			regWordARM(&dst[0], &rows[0], &table[0], count, pitchB, g)
		}
	}
	if count < m {
		regByteARM(&dst[4*count], &rows[g*count], &table[0], m-count, pitchB, g)
	}
}
