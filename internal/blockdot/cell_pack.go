package blockdot

import (
	"math/bits"

	"fmatrix/rowspan"
)

// Each element stores votes(ab)-votes(ac), votes(ad)-votes(ac).
// Subtracting the score of the original order removes a whole counter.
// Only cells outside the already selected dense ranges can affect it.
type cellVotes [][2]int

func (v cellVotes) tally(row []int8, mask *slotMask, ranges []rowspan.Run, width int) {
	first := 0
	for _, r := range ranges {
		v.tallyGap(row, mask, first, r.Start)
		first = r.End
	}
	v.tallyGap(row, mask, first, width)
}

// A mask bit represents a pair. Combine adjacent bits, visit only
// nonempty cells and read their coefficients while the row is in hand.
func (v cellVotes) tallyGap(row []int8, mask *slotMask, first, end int) {
	if first >= end {
		return
	}
	for j := first &^ 31; j < end; j += 32 {
		x := mask[j>>5]
		x = (x | x>>1) & 0x55555555
		if j < first {
			x &= ^uint32(0) << uint(first-j)
		}
		if j+32 > end {
			x &= (uint32(1) << uint(end-j)) - 1
		}
		for ; x != 0; x &= x - 1 {
			i := (j + bits.TrailingZeros32(x)) / 2
			switch cellVote(readCell(row[4*i:])) {
			case 0:
				v[i][0]--
				v[i][1]--
			case 1:
				v[i][0]++
			case 2:
				v[i][1]++
			}
		}
	}
}

// Return a zero-padded word in the order ac,bd used by cellVote and
// matchCell. This is independent of native byte order and alignment.
func readCell(row []int8) uint32 {
	if len(row) >= 4 {
		return uint32(uint8(row[0])) | uint32(uint8(row[2]))<<8 |
			uint32(uint8(row[1]))<<16 | uint32(uint8(row[3]))<<24
	}
	x := uint32(uint8(row[0]))
	if len(row) > 1 {
		x |= uint32(uint8(row[1])) << 16
	}
	if len(row) > 2 {
		x |= uint32(uint8(row[2])) << 8
	}
	return x
}

// Count records eliminated by one level. Tie order is ac, ab, ad.
func (v cellVotes) saving(shift uint, codes []byte) int {
	saved := 0
	span := 1 << shift
	for i := 0; i < len(v); i += span {
		var totals [3]int
		for _, x := range v[i:min(i+span, len(v))] {
			totals[1] += x[0]
			totals[2] += x[1]
		}
		winner := cellWinner(totals)
		saved += totals[winner]
		if codes != nil {
			codes[i>>shift] = winner
		}
	}
	return saved
}

func (v cellVotes) choose() (cellOrder, int) {
	var q cellOrder
	best, saved, tags := 0, 0, 0
	for _, shift := range [...]uint{16, 2, 0} {
		n := 1 + ((len(v) - 1) >> shift)
		s := v.saving(shift, nil)
		if gain := 4*s - n; gain > best {
			best, saved, tags = gain, s, n
			q.shift = shift
		}
	}
	if tags != 0 {
		q.codes = make([]byte, tags)
		v.saving(q.shift, q.codes)
	}
	return q, saved
}

// Directly encode one gap. A position is a slot in the current
// segment, whereas the order is indexed by the global cell number.
func (q cellOrder) emitGap(out []uint32, row []int8, base, first, end int) int {
	n := 0
	for j := first; j < end; j += 2 {
		x := readCell(row[2*j:])
		if x == 0 {
			continue
		}
		x = matchCell(x, q.code(base+j/2))
		if x&65535 != 0 {
			out[n] = uint32(j)<<panelPairShift | x&65535
			n++
		}
		if x>>16 != 0 {
			out[n] = uint32(j+1)<<panelPairShift | x>>16
			n++
		}
	}
	return n
}

// A nonempty four-coefficient cell remains nonempty, so no descriptor
// flags or extension offsets change. Only the exception counts change.
// Emit each record once and update the count after the last gap.
func (q cellOrder) emitChain(p *Patch4, src []int8, segments int) {
	at, w, t := 0, 0, 0
	for i, d := range p.desc {
		if d == 0 {
			continue
		}
		base := (i % segments) * (sliceSlots / 2)
		end := (i/segments + 1) * p.k
		start := end - p.k + 4*base
		row := src[start:min(start+2*sliceSlots, end)]
		width := naturalSlots(len(row))
		if d&denseFlag == 0 {
			n := q.emitGap(p.sparse[at:], row, base, 0, width)
			p.desc[i] = uint32(n)
			at += n
			continue
		}
		mixed := d&mixedFlag != 0
		before, counter := at, t
		if mixed {
			t++
		}
		prev, first := 0, int((d&positionMask)>>16)
		for {
			if mixed {
				at += q.emitGap(p.sparse[at:], row, base, prev, first)
			}
			size := int(uint16(d)) + int(d&1)
			prev = first + size
			dst := p.dense[w : w+2*size]
			copy(dst, row[2*first:min(2*prev, len(row))])
			for j := 0; j < len(dst); j += 4 {
				switch q.code(base + first/2 + j/4) {
				case 1:
					dst[j+2], dst[j+1] = dst[j+1], dst[j+2]
				case 2:
					dst[j+2], dst[j+3] = dst[j+3], dst[j+2]
				}
			}
			w += len(dst)
			if d&1 == 0 {
				break
			}
			d = p.outside[t]
			t++
			first = prev + int(d>>panelPairShift)
		}
		if mixed {
			at += q.emitGap(p.sparse[at:], row, base, prev, width)
			p.outside[counter] = uint32(at - before)
		}
	}
	if at != len(p.sparse) || t != len(p.outside) || w != len(p.dense) {
		panic("blockdot: inconsistent direct cell count")
	}
}
