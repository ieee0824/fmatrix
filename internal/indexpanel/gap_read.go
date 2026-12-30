//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && panel32probe && octetprobe && pairvoteprobe && splitvoteprobe && jumpprobe && affineprobe && shortenprobe && duoprobe && regscanprobe && slotsprobe && relayprobe && bundleprobe && nineprobe && gapprobe)

package indexpanel

import "encoding/binary"

// The A32 loop forms five times its fourth parameter with a shifted
// ADD. Encode an arbitrary byte distance modulo 2^32, using
// 5 * 0xcccccccd = 4 * 2^32 + 1. Only the final distance is used
// for addressing. This calls the original loop, including its prologue.
func gapPitch(span int) int { return int(uint32(8*span) * 0xcccccccd) }

func (p *GapPlan) gapGo(dst []int32, b []int8, w []uint32) {
	d := p.relay.data
	n := 1 + int(d[0]&15)
	split := 64 * (1 + int(d[0]>>4))
	origin, first, span := gapBases(d)
	tmp, table := w[2*origin:2*origin+split:2*origin+split], w
	donor := len(table)/2 - int(binary.LittleEndian.Uint16(d[6:]))
	at := relayHeader + n*relayMeta
	for j := range n {
		h := relayHeader + relayMeta*j
		size, q := (int(d[h])+7)/8, int(d[h+1])+1
		base := ninePos(d, j)
		for r := range size * 2 {
			var vals [4]uint64
			for i, id := range d[at : at+4] {
				vals[i] = codeInput(b, int(id), false)
			}
			at += 4
			roundBlockGo(tmp[32*r:], 0, vals[:], false)
		}
		for x := range q {
			putRoundEntry(table, base+x, nineSum(tmp, d[at:at+size]))
			at += size
		}
	}
	at = (at + 1) &^ 1
	for j := range 9 {
		h := relayHeader + relayMeta*j
		base, q := ninePos(d, j), int(d[h+1])+1
		for i := 0; i < int(d[h+3]); i++ {
			x, z := int(d[at]), int(d[at+1])
			putRoundEntry(table, base+q+i, roundAdd(roundEntry(table, base+x), roundEntry(table, donor+z), false))
			at += 2
		}
	}
	at = (at + 3) &^ 3
	const step = 12
	for row := range p.relay.m {
		var sum uint64
		for j := range 9 {
			word := binary.LittleEndian.Uint32(d[at+4*(j/3):])
			if j == 5 {
				word &^= 1 << 31
			}
			index := first + int(word>>(11*(j%3))&2047)
			if j >= 5 {
				index += span
			}
			sum = roundAdd(sum, roundEntry(table, index), false)
		}
		projectStore(dst[4*row:], sum)
		at += step
	}
	if at == len(d) {
		return
	}
	at = (at + 1) &^ 1
	for start := 0; start < p.relay.m; start += 256 {
		count := int(binary.LittleEndian.Uint16(d[at:]))
		at += 2
		for range count {
			pos := 4 * (start + int(d[at]))
			v := roundEntry(table, donor+int(d[at+1]))
			for j := range 4 {
				dst[pos+j] += int32(int16(v >> (16 * j)))
			}
			at += 2
		}
	}
}

func (p *GapPlan) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.relay.m <= 0 || len(dst) != 4*p.relay.m || len(b) != 4*p.relay.k || len(w) < p.WorkLen4() {
		return ErrShape
	}
	w = w[:p.WorkLen4()]
	if !p.gapNative(dst, b, w) {
		p.gapGo(dst, b, w)
	}
	return nil
}
