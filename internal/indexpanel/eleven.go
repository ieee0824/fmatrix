//go:build !armprobe || elevenprobe

package indexpanel

import "math"

// Eleven packs the same six pairs and sorted four singles as Local.
// The per-plan 330-entry dictionary is included in Bytes.
type Eleven struct {
	core  Quota // same T(B); two pair words per row, not three
	lo    []uint16
	hi    []byte
	upper [330]uint32
}

// The sorted high nibbles form a multiset of four numbers in [0,8).
// Colexicographic rank of (a,b+1,c+2,d+3) out of 11 elements.
func highRank(s uint32) uint32 {
	u := [8]uint32{0, 1, 3, 6, 10, 15, 21, 28}    // C(b+1,2)
	v := [8]uint32{0, 1, 4, 10, 20, 35, 56, 84}   // C(c+2,3)
	z := [8]uint32{0, 1, 5, 15, 35, 70, 126, 210} // C(d+3,4)
	return (s >> 4 & 7) + u[s>>12&7] + v[s>>20&7] + z[s>>28&7]
}

func (p *Eleven) dictionary() {
	i := 0
	for d := uint32(0); d < 8; d++ {
		for c := uint32(0); c <= d; c++ {
			for b := uint32(0); b <= c; b++ {
				for a := uint32(0); a <= b; a++ {
					p.upper[i] = a<<4 | b<<12 | c<<20 | d<<28
					i++
				}
			}
		}
	}
}

func lowDigits(s uint32) uint16 {
	x := s & 0x0f0f0f0f
	x = (x | x>>4) & 0x00ff00ff
	return uint16(x | x>>8)
}

func (p *Eleven) singles(rank uint32, lo uint16) uint32 {
	x := uint32(lo)
	x = (x | x<<8) & 0x00ff00ff
	x = (x | x<<4) & 0x0f0f0f0f
	return p.upper[rank] | x
}

// PackEleven consumes sorted, distinct positions and streams the three
// intermediate words through a bounded tile. No full 12m buffer is built.
func PackEleven(cols []byte, m, k, d int) (*Eleven, error) {
	if k != 128 || d != 16 || m < 1 || m > math.MaxInt/32 || len(cols) != m*16 {
		return nil, ErrShape
	}
	var h localRanks
	h.init()
	p := &Eleven{core: Quota{words: make([]uint32, 2*m), pairs: 6}, lo: make([]uint16, m), hi: make([]byte, m)}
	p.dictionary()
	const tile = 64
	var temp [3 * tile]uint32
	for i := 0; i < m; i += tile {
		n := min(m-i, tile)
		if !localTile(temp[:3*n], cols[16*i:16*(i+n)], &h) {
			return nil, ErrShape
		}
		for j := range n {
			s := temp[3*j+2]
			rank := highRank(s)
			// Pair 2 is always below 756, leaving bit 20 free.
			p.core.words[2*(i+j)] = temp[3*j] | (rank>>8)<<20
			p.core.words[2*(i+j)+1] = temp[3*j+1]
			p.lo[i+j] = lowDigits(s)
			p.hi[i+j] = byte(rank)
		}
	}
	return p, nil
}

func (p *Eleven) Bytes() int    { return p.core.Bytes() + 2*len(p.lo) + len(p.hi) + 4*len(p.upper) }
func (p *Eleven) WorkLen4() int { return p.core.WorkLen4() }

func (p *Eleven) row(i int) [3]uint32 {
	x := p.core.words[i*2]
	rank := uint32(p.hi[i]) | (x >> 12 & 256)
	return [3]uint32{x &^ (1 << 20), p.core.words[i*2+1], p.singles(rank, p.lo[i])}
}

func (p *Eleven) Mul4(dst []int32, b []int8, work []uint32) error {
	if p == nil || len(p.lo) == 0 || len(dst) != 4*len(p.lo) || len(b) != 512 || len(work) < p.WorkLen4() {
		return ErrShape
	}
	native := quotaNative(b, work)
	p.core.fill(work, b, native)
	if native {
		elevenRows(&dst[0], &b[0], &p.core.words[0], &work[0], len(p.lo), &p.lo[0], &p.hi[0], &p.upper[0])
	} else {
		for i := range p.lo {
			row := p.row(i)
			q := Quota{words: row[:], pairs: 6}
			q.scalar(dst[i*4:i*4+4], b, work)
		}
	}
	return nil
}
