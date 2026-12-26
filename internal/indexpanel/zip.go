//go:build !armprobe || rivalprobe

package indexpanel

import "math/bits"

// Zip is the four-byte window code. Its lookup maps the high digits
// of four pairs to the additive part of their four table indices.
// The low digits live in the row, not in this lookup.
type Zip struct {
	words []uint32
	high  []uint64
	carry bool
}

type zipChoose [13][9]uint16

func (ch *zipChoose) init() {
	ch[0][0] = 1
	for n := 1; n < len(ch); n++ {
		ch[n][0] = 1
		for k := 1; k <= 8; k++ {
			ch[n][k] = ch[n-1][k-1] + ch[n-1][k]
		}
	}
}

const (
	zipStride uint64 = 1 | 1<<12 | 1<<26 | 1<<38
	zipCopies uint64 = 1 | 1<<16 | 1<<32
)

// (floor(u/4), floor(u/4)+floor(e/4)) is nondecreasing across
// the four pairs. Rank the eight digits in colex order. The four
// right-anchored shapes get their own one or two high entries.
func zipEncode(mask uint32, carry bool, ch *zipChoose) (uint32, uint64) {
	start := mask & 127
	b := 1 - int(mask>>31)
	var tag uint16
	var low uint32
	var high uint64
	for j, s := range [4]uint{0, 12, 26, 38} {
		x := bits.LeadingZeros32(mask)
		mask &^= 1 << (31 - x)
		y := bits.LeadingZeros32(mask)
		mask &^= 1 << (31 - y)
		base, dist := b+2*j, uint(8)
		e := y - x - 1
		if carry {
			base, dist = b+j, 7
			e = y - x - ((int(start) + x) >> 7)
		}
		u := x - base
		a, d := u>>2, e>>2
		tag += ch[a+2*j][2*j+1] + ch[a+d+2*j+1][2*j+2]
		high |= uint64(base+4*a+(4*d<<dist)) << s
		low |= uint32(u&3)<<(s&15) | uint32(e&3)<<((s+8)&15)
		if b == 0 && j == 3 {
			tag = 165
			if carry {
				tag = 495 + uint16(a)
			}
		}
	}
	return start | uint32(tag)<<7 | low<<16, high
}

// PackZip accepts exactly the supports admitted by PackWindow.
// Carry folds the wrap of the starting positions into the distances.
func PackZip(cols []byte, m, k, d int, carry bool) (*Zip, error) {
	if k != 128 || d != 16 || !validColumns(cols, m, k, d) {
		return nil, ErrShape
	}
	n := 166
	if carry {
		n = 497
	}
	p := &Zip{words: make([]uint32, m), high: make([]uint64, n), carry: carry}
	var ch zipChoose
	ch.init()
	for i := range m {
		mask, _, ok := winCode((*[16]byte)(cols[16*i:]))
		if !ok {
			return nil, ErrShape
		}
		code, top := zipEncode(mask, carry, &ch)
		p.words[i] = code
		p.high[code>>7&511] = top
	}
	return p, nil
}

func (p *Zip) Bytes() int    { return 4*len(p.words) + 8*len(p.high) }
func (p *Zip) WorkLen4() int { return 2 * winEntries }

// For both codes the high entry and low digits can be obtained in
// parallel. Return actual zero-based physical pair ranks for Go.
func zipRanks(word uint32, high uint64, carry bool) uint64 {
	t := uint64(word>>16) * zipCopies
	v := high + uint64(word&127)*zipStride
	if carry {
		low := t&(3*zipStride) | (t&(0x300*zipStride))>>1
		return v + low - 128*zipStride
	}
	v += t & (0x303 * zipStride)
	return v&(127*zipStride) | (v&(0xf00*zipStride))>>1
}

func (p *Zip) Mul4(dst []int32, b []int8, work []uint32) error {
	if p == nil || len(p.words) == 0 || len(dst) != 4*len(p.words) || len(b) != 512 || len(work) < p.WorkLen4() {
		return ErrShape
	}
	native := quotaNative(b, work)
	winFill(work, b, native)
	if native {
		zipRows(&dst[0], &p.words[0], &work[0], &p.high[0], len(p.words), p.carry)
		return nil
	}
	for i, word := range p.words {
		packed := zipRanks(word, p.high[word>>7&511], p.carry)
		for c := range 4 {
			j, shift := c>>1, 16*(c&1)
			sum := int32(int16(work[2*(winPairs+int(word&127))+j] >> shift))
			for _, s := range [4]uint{0, 12, 26, 38} {
				sum -= int32(int16(work[2*int(packed>>s&2047)+j] >> shift))
			}
			dst[4*i+c] = sum
		}
	}
	return nil
}
