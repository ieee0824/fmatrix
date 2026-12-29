//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && panel32probe && octetprobe && pairvoteprobe && splitvoteprobe && jumpprobe && affineprobe && shortenprobe && duoprobe && regscanprobe && slotsprobe && relayprobe && bundleprobe && nineprobe)

package indexpanel

import "encoding/binary"

// Decode positions from the actual scan stream. No auxiliary array of
// unpacked rows is retained by either reader.
func (p *NinePlan) decode(row []byte) (indices [9]int) {
	d := p.relay.data
	pitch := int(binary.LittleEndian.Uint16(d[2:]))
	switch p.mode {
	case NineOrdinary:
		for j := range 9 {
			indices[j] = j*pitch + int(row[j])
		}
	case NineTriple:
		for j := range 3 {
			w := binary.LittleEndian.Uint32(row[4*j:])
			for v := range 3 {
				indices[j*3+v] = 3*j*pitch + int(w>>(10*v)&1023)
			}
		}
	case NineDouble, NinePipe:
		for j := range 3 {
			w := binary.LittleEndian.Uint32(row[4*j:])
			if j == 1 {
				w &^= 1 << 31
			}
			for v := range 3 {
				i := j*3 + v
				indices[i] = int(w >> (11 * v) & 2047)
				if i >= 5 {
					indices[i] += 5 * pitch
				}
			}
		}
	case NineMirror, NineSeed:
		for r := 0; r < 8; r += 2 {
			origin := nineBase(d, r)
			indices[r] = origin + int(row[r])
			indices[r+1] = origin - int(row[r+1])
		}
		indices[8] = nineBase(d, 6) + 256 + int(row[8])
	}
	return
}

func nineBase(d []byte, right int) int {
	return ninePos(d, right) - int(d[relayHeader+right*relayMeta+2])
}

func nineSum(tmp []uint32, mask []byte) uint64 {
	var x uint64
	for j, id := range mask {
		x = roundAdd(x, roundEntry(tmp, 32*j+int(id&15)), false)
		x = roundAdd(x, roundEntry(tmp, 32*j+16+int(id>>4)), false)
	}
	return x
}

func nineShiftGo(w []uint32, n int, delta uint64) {
	for i := range n {
		putRoundEntry(w, i, roundAdd(roundEntry(w, i), delta, false))
	}
}

// Right and left entries have a common physical origin when both are
// full. Add R[0]-L[0] to every L entry. Table 8 absorbs the inverse
// once per product. Both zero IDs are originals, never added recipes.
func (p *NinePlan) nineGo(dst []int32, b []int8, w []uint32) {
	d := p.relay.data
	n := 1 + int(d[0]&15)
	split := 64 * (1 + int(d[0]>>4))
	tmp, table := w[:split:split], w[split:]
	donor := len(table)/2 - int(binary.LittleEndian.Uint16(d[6:]))
	at := relayHeader + n*relayMeta
	var carry uint64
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
		shared := p.mode >= NineMirror && j < 8 && j&1 != 0 && d[h+2] != 0
		if p.mode == NineSeed {
			if shared {
				delta := roundAdd(roundEntry(table, ninePos(d, j-1)), affineNeg(nineSum(tmp, d[at:at+size])), false)
				carry = roundAdd(carry, affineNeg(delta), false)
				nineShiftGo(tmp, 16, delta)
			} else if j == 8 && carry != 0 {
				nineShiftGo(tmp, 16, carry)
			}
		}
		for x := range q {
			putRoundEntry(table, base+x, nineSum(tmp, d[at:at+size]))
			at += size
		}
		if p.mode == NineMirror {
			if shared {
				delta := roundAdd(roundEntry(table, ninePos(d, j-1)), affineNeg(roundEntry(table, base)), false)
				carry = roundAdd(carry, affineNeg(delta), false)
				nineShiftGo(table[2*base:], q, delta)
			} else if j == 8 && carry != 0 {
				nineShiftGo(table[2*base:], q, carry)
			}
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
	step := p.stride()
	for row := range p.relay.m {
		var sum uint64
		for _, index := range p.decode(d[at : at+step]) {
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

func (p *NinePlan) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.relay.m <= 0 || len(dst) != 4*p.relay.m || len(b) != 4*p.relay.k || len(w) < p.WorkLen4() {
		return ErrShape
	}
	w = w[:p.WorkLen4()]
	if !p.nineNative(dst, b, w) {
		p.nineGo(dst, b, w)
	}
	return nil
}
