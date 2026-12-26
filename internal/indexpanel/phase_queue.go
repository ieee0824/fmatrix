//go:build !armprobe || phaseprobe

package indexpanel

import "math/bits"

// Layout for b complete blocks followed by a short tail:
//
//	5*b tag words, 27*b reference words in phase order, 0..31 raw words.
//
// Two scans at packing time avoid an m-entry temporary array. The 14
// insertion positions are not retained and no row numbers are stored.
func (p *Phases) packQueue(cols []byte) bool {
	var next [14]int
	blocks := len(p.data) / 32
	for i := range len(p.data) {
		x, mask, ok := foldMask((*[16]byte)(cols[16*i:]))
		if !ok {
			return false
		}
		if i >= 32*blocks {
			p.data[i] = phaseCode(x, mask, true)
			continue
		}
		j := phaseNumber(x, true)
		label := phaseLabel(j)
		for k := range 5 {
			p.data[5*(i/32)+k] |= (label >> k & 1) << (i & 31)
		}
		next[j]++
	}
	at := 0
	for j, n := range next {
		next[j] = at
		at += n
	}
	buf := p.data[5*blocks : 32*blocks]
	for i := 0; i < 32*blocks; i++ {
		x, mask, _ := foldMask((*[16]byte)(cols[16*i:]))
		v := phaseCode(x, mask, true)
		j := int(v >> 28)
		low := phaseOmitted(phaseAt(j, true).size)
		q := v&low | (v&0xfffffff)>>1&^low
		bit := 27 * next[j]
		next[j]++
		buf[bit/32] |= q << (bit & 31)
		if bit&31 > 5 {
			buf[bit/32+1] |= q >> (32 - (bit & 31))
		}
	}
	return true
}

func phaseQueueOutput(dst []int32, w, words []uint32, j uint32, p phaseLayout, cursor int) int {
	a, b, c := p.rowBases()
	blocks := len(words) / 32
	buf := words[5*blocks : 32*blocks]
	low := phaseOmitted(p.size)
	for group := 0; group < blocks; group++ {
		// The final tag group is followed by at least 27 data words.
		// phaseTest uses only its first five words.
		tags := (*[32]uint32)(words[5*group:])
		for r := phaseTest(tags, j); r != 0; r &= r - 1 {
			bit := 27 * cursor
			cursor++
			q := buf[bit/32] >> (bit & 31)
			if bit&31 > 5 {
				q |= buf[bit/32+1] << (32 - (bit & 31))
			}
			v := q&low | ((q&0x7ffffff)&^low)<<1
			phaseOutput(dst, 32*group+bits.TrailingZeros32(r), phaseResult(w, v, a, b, c))
		}
	}
	return cursor
}
