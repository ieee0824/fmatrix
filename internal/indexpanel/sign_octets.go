//go:build !armprobe || (bytepassesprobe && lanesprobe && seamsprobe && passesprobe && signsprobe && tritprobe && code16probe && statesprobe)

package indexpanel

import (
	"encoding/binary"
	"math/bits"
)

// SignOctets holds four planes of m words, one bit per left sign.
// Bytes in each word are inverse Gray ranks, except the final 32
// signs in OctetJoin which use the five ranks of SignSeams.
type SignOctets struct {
	data    []byte
	m, mode int
}

const (
	OctetFull  = iota // 4 passes, 8 KiB separate workspace
	OctetTail         // 4 passes, borrow from the end of dst, widen backward
	OctetSplit        // 3 passes of 32 then two of 16, borrow from the front
	OctetJoin         // 3 passes of 32, then five groups of 7,7,6,6,6
	OctetPairs        // 8 passes of 16, always 4 KiB
	octetModes
)

func (p *SignOctets) Bytes() int { return len(p.data) }
func (p *SignOctets) WorkLen4() int {
	if p.mode == OctetFull {
		return 2048
	}
	return 1024
}

func octetRanks(word uint32) uint32 {
	word ^= word >> 1 & 0x7f7f7f7f
	word ^= word >> 2 & 0x3f3f3f3f
	return word ^ (word >> 4 & 0x0f0f0f0f)
}

// PackSignOctets checks all m*128 left entries, which must be -1 or +1.
// Only OctetFull and OctetPairs support fewer than 512 rows.
func PackSignOctets(a []int8, m, k, mode int) (*SignOctets, error) {
	if m < 1 || m > 4096 || k != 128 || len(a) != 128*m || mode < 0 || mode >= octetModes ||
		(m < 512 && mode != OctetFull && mode != OctetPairs) {
		return nil, ErrShape
	}
	p := &SignOctets{make([]byte, 16*m), m, mode}
	var flags uint32
	for i := range m {
		for pass := range 4 {
			x, q := signTranspose(a[128*i+32*pass:])
			flags |= q
			rank := octetRanks(x)
			if mode == OctetJoin && pass == 3 {
				rank = seamRanks(x)
			}
			binary.LittleEndian.PutUint32(p.data[4*(pass*m+i):], rank)
		}
	}
	if flags&^0x02020202 != 0 {
		return nil, ErrShape
	}
	return p, nil
}

// Build two 256-entry tables of four signed halfwords each. Slot x
// encodes the signs in x^(x>>1), from least to most significant.
func octetTables(w []uint32, b []int8, col int) {
	for g := range 2 {
		var delta [8]uint64
		var v uint64
		for j := range 8 {
			u := codeInput(b, col+8*g+j, false)
			delta[j] = roundAdd(u, u, false)
			v = roundAdd(v, tritMinus(u), false)
		}
		putRoundEntry(w, 256*g, v)
		for i := 1; i < 256; i++ {
			j := bits.TrailingZeros(uint(i))
			d := delta[j]
			if i&(2<<j) != 0 {
				d = tritMinus(d)
			}
			v = roundAdd(v, d, false)
			putRoundEntry(w, 256*g+i, v)
		}
	}
}

// Mul4 multiplies by a row-major int8[128][4]. The entire output is
// available as scratch until return. Left, right, work and output
// must be disjoint, with no alignment requirement on the caller.
func (p *SignOctets) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m < 1 || len(dst) != 4*p.m || len(b) != 512 || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if !p.nativeOctets(dst, b, w) {
		p.mulGo(dst, b, w)
	}
	return nil
}

// Portable implementation: process one pair of bytes at a time.
// This route is also used for awkwardly aligned buffers on ARM.
func (p *SignOctets) mulGo(dst []int32, b []int8, w []uint32) {
	tmp := dst[2*p.m:]
	for h := 0; h < 8; h++ {
		seam := h == 6 && p.mode == OctetJoin
		var starts [5]int
		if seam {
			starts = makeSeams(w, b, 96, true)
		} else {
			octetTables(w, b, 16*h)
		}
		for i := range p.m {
			var sum uint64
			if h > 0 {
				sum = uint64(uint32(tmp[2*i])) | uint64(uint32(tmp[2*i+1]))<<32
			}
			q := p.data[4*((h/2)*p.m+i):]
			if seam {
				x := binary.LittleEndian.Uint32(q) ^ 0xfc0fc07f
				for j, bits := range seamWidths {
					sum = roundAdd(sum, roundEntry(w, starts[j]+int(x&((1<<bits)-1))), false)
					x >>= bits
				}
			} else {
				j := 2 * (h % 2)
				sum = roundAdd(sum, roundEntry(w, int(q[j])), false)
				sum = roundAdd(sum, roundEntry(w, 256+int(q[j+1])), false)
			}
			if seam || h == 7 {
				projectStore(dst[4*i:], sum)
			} else {
				tmp[2*i], tmp[2*i+1] = int32(sum), int32(sum>>32)
			}
		}
		if seam {
			return
		}
	}
}
