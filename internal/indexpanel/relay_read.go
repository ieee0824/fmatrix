//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && panel32probe && octetprobe && pairvoteprobe && splitvoteprobe && jumpprobe && affineprobe && shortenprobe && duoprobe && regscanprobe && slotsprobe && relayprobe)

package indexpanel

import "encoding/binary"

func (p *RelayPlan) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m <= 0 || len(dst) != 4*p.m || len(b) != 4*p.k || len(w) < p.WorkLen4() {
		return ErrShape
	}
	w = w[:p.WorkLen4()]
	if !p.relayNative(dst, b, w) {
		p.relayGo(dst, b, w)
	}
	return nil
}

func (p *RelayPlan) relayGo(dst []int32, b []int8, w []uint32) {
	d := p.data
	n, g := 1+int(d[0]&15), p.Groups()
	pitch := int(binary.LittleEndian.Uint16(d[2:]))
	split := 64 * (1 + int(d[0]>>4))
	tmp, table := w[:split:split], w[split:]
	donor := len(table)/2 - int(binary.LittleEndian.Uint16(d[6:]))
	at := relayHeader + n*relayMeta
	for j := range n {
		h := relayHeader + relayMeta*j
		size, q := (int(d[h])+7)/8, 1+int(d[h+1])
		base := j*pitch + int(d[h+2])
		if j == g {
			base = donor
		}
		for r := range size * 2 {
			var vals [4]uint64
			for i, id := range d[at : at+4] {
				vals[i] = codeInput(b, int(id), false)
			}
			at += 4
			roundBlockGo(tmp[32*r:], 0, vals[:], false)
		}
		for x := range q {
			var sum uint64
			for i, id := range d[at : at+size] {
				sum = roundAdd(sum, roundEntry(tmp, 32*i+int(id&15)), false)
				sum = roundAdd(sum, roundEntry(tmp, 32*i+16+int(id>>4)), false)
			}
			putRoundEntry(table, base+x, sum)
			at += size
		}
	}
	at = (at + 1) &^ 1
	for j := range g {
		h := relayHeader + relayMeta*j
		base := j*pitch + int(d[h+2])
		q, added := 1+int(d[h+1]), int(d[h+3])
		replaced := int(binary.LittleEndian.Uint16(d[h+4:]))
		for i := range added + replaced {
			x, z := int(d[at]), int(d[at+1])
			to := base + x
			if i < added {
				to = base + q + i
			}
			putRoundEntry(table, to, roundAdd(roundEntry(table, base+x), roundEntry(table, donor+z), false))
			at += 2
		}
	}
	at = (at + 3) &^ 3
	for i := range p.m {
		var sum uint64
		for j, x := range d[at : at+g] {
			sum = roundAdd(sum, roundEntry(table, j*pitch+int(x)), false)
		}
		projectStore(dst[4*i:], sum)
		at += g
	}
	if at == len(d) {
		return
	}
	at = (at + 1) &^ 1
	for start := 0; start < p.m; start += 256 {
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
