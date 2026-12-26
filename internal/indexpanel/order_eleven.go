//go:build !armprobe || orderprobe

package indexpanel

import (
	"math"
	"math/bits"
)

// OrderEleven has the same pair table as Eleven. Its three narrow
// singleton bytes need no rank dictionary. Order is meaningful only
// inside a pair of fields; the reduction itself is commutative.
type OrderEleven struct {
	core Quota
	lo   []uint16
	hi   []byte
}

// The first two pair IDs are distinct and both fit 10 bits. The last
// two wide IDs are also distinct. The middle field in x needs just 10
// bits since at least three pairs come from the ten half-groups.
func orderCode(x, y, s uint32) (uint32, uint32, uint32) {
	z := 4 - bits.OnesCount32(s&0x40404040)
	if (x&1023 > y&1023) != (z&1 != 0) {
		t := (x ^ y) & 1023
		x, y = x^t, y^t
	}
	if (x>>21 > y>>21) != (z&2 != 0) {
		t := (x ^ y) & 0xffe00000
		x, y = x^t, y^t
	}
	digits := (s & 63) | ((s >> 2) & 0xfc0) | ((s >> 4) & 0x3f000) | ((s >> 6) & 0xfc0000)
	return x | uint32(z>>2)<<20, y, digits
}

func orderSingles(x, y, v uint32) uint32 {
	z := x >> 18 & 4
	if x > y {
		z += 2
	} // The most significant IDs cannot tie.
	if x&1023 > y&1023 {
		z++
	}
	return 0x40404040<<(8*z) | v&63 | v<<2&0x3f00 | v<<4&0x3f0000 | v<<6&0x3f000000
}

func PackOrderEleven(cols []byte, m, k, d int) (*OrderEleven, error) {
	if k != 128 || d != 16 || m < 1 || m > math.MaxInt/32 || len(cols) != m*16 {
		return nil, ErrShape
	}
	var h localRanks
	h.init()
	p := &OrderEleven{core: Quota{words: make([]uint32, 2*m), pairs: 6}, lo: make([]uint16, m), hi: make([]byte, m)}
	const tile = 64
	var temp [3 * tile]uint32
	for i := 0; i < m; i += tile {
		n := min(m-i, tile)
		if !localTile(temp[:3*n], cols[16*i:16*(i+n)], &h) {
			return nil, ErrShape
		}
		for j := range n {
			x, y, v := orderCode(temp[3*j], temp[3*j+1], temp[3*j+2])
			p.core.words[2*(i+j)], p.core.words[2*(i+j)+1] = x, y
			p.lo[i+j], p.hi[i+j] = uint16(v), byte(v>>16)
		}
	}
	return p, nil
}

func (p *OrderEleven) Bytes() int    { return p.core.Bytes() + 2*len(p.lo) + len(p.hi) }
func (p *OrderEleven) WorkLen4() int { return p.core.WorkLen4() }
func (p *OrderEleven) row(i int) [3]uint32 {
	x, y := p.core.words[i*2], p.core.words[i*2+1]
	s := orderSingles(x, y, uint32(p.lo[i])|uint32(p.hi[i])<<16)
	return [3]uint32{x &^ (1 << 20), y, s}
}

func (p *OrderEleven) Mul4(dst []int32, b []int8, work []uint32) error {
	if p == nil || len(p.lo) == 0 || len(dst) != 4*len(p.lo) || len(b) != 512 || len(work) < p.WorkLen4() {
		return ErrShape
	}
	native := quotaNative(b, work)
	p.core.fill(work, b, native)
	if native {
		orderRows(&dst[0], &b[0], &p.core.words[0], &work[0], len(p.lo), &p.lo[0], &p.hi[0])
	} else {
		for i := range p.lo {
			row := p.row(i)
			q := Quota{words: row[:], pairs: 6}
			q.scalar(dst[i*4:i*4+4], b, work)
		}
	}
	return nil
}
