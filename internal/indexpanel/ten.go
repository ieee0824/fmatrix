//go:build !armprobe || tenprobe

package indexpanel

import (
	"math"
	"math/bits"
)

// Ten records 55 bits for the sorted six pair IDs and 25 bits for
// their four remaining singleton columns. The fixed lookup arrays
// belong to the plan and are counted in full by Bytes.
type Ten struct {
	base  Eleven // uses core.words, lo and upper, no hi stream
	meta  [512]uint16
	left  [364]uint16
	right [325]uint16
}

func (p *Ten) dictionary() (first [25]uint32) {
	p.base.dictionary()
	next := 0
	for s := 0; s <= 24; s++ {
		l := min(11, s) + 1
		a := bits.Len(uint(l*(l+1)*(l+2)/6 - 1))
		r := (26 - s) * (25 - s) / 2
		first[s] = uint32(next)
		n := (r<<a + 1023) >> 10
		for j := range n {
			p.meta[next] = uint16(s | a<<5 | j<<9)
			next++
		}
	}
	i := 0
	for c := 0; c < 12; c++ {
		for b := 0; b <= c; b++ {
			for a := 0; a <= b; a++ {
				p.left[i] = uint16(a | b<<4 | c<<8)
				i++
			}
		}
	}
	i = 0
	for b := 0; b < 25; b++ {
		for a := 0; a <= b; a++ {
			p.right[i] = uint16((24 - b) | (24-a)<<5)
			i++
		}
	}
	return
}

func (p *Ten) pairCode(first *[25]uint32, a [6]uint32) uint32 {
	x, y, z := a[0]>>6, a[1]>>6, a[2]>>6
	s, u, v := a[3]>>6, 24-(a[5]>>6), 24-(a[4]>>6)
	l := x + y*(y+1)/2 + z*(z+1)*(z+2)/6
	r := u + v*(v+1)/2
	block := first[s]
	shift := p.meta[block] >> 5 & 15
	return block<<10 + (r<<shift | l)
}

func (p *Ten) digits(code uint32) (uint32, uint32, uint32) {
	t := uint32(p.meta[code>>10])
	r := t>>9<<10 | code&1023
	shift := t >> 5 & 15
	left := uint32(p.left[r&((1<<shift)-1)])
	right := uint32(p.right[r>>shift])
	return left, t & 31, right
}

func (p *Ten) encode(first *[25]uint32, w, u, s uint32) (uint32, uint32, uint16) {
	a := [6]uint32{w & 1023, w >> 10 & 1023, w >> 21, u & 1023, u >> 10 & 2047, u >> 21}
	for i := 1; i < 6; i++ {
		v := a[i]
		j := i
		for j > 0 && a[j-1] > v {
			a[j] = a[j-1]
			j--
		}
		a[j] = v
	}
	sr := highRank(s)
	x := p.pairCode(first, a) | a[0]&63<<19 | a[1]&63<<25 | sr>>8<<31
	y := a[2]&63 | a[3]&63<<6 | a[4]&63<<12 | a[5]&63<<18 | sr<<24
	return x, y, lowDigits(s)
}

func PackTen(cols []byte, m, k, d int) (*Ten, error) {
	if k != 128 || d != 16 || m < 1 || m > math.MaxInt/32 || len(cols) != m*16 {
		return nil, ErrShape
	}
	var h localRanks
	h.init()
	p := &Ten{base: Eleven{core: Quota{words: make([]uint32, 2*m), pairs: 6}, lo: make([]uint16, m)}}
	first := p.dictionary()
	const tile = 64
	var temp [3 * tile]uint32
	for i := 0; i < m; i += tile {
		n := min(m-i, tile)
		if !localTile(temp[:3*n], cols[16*i:16*(i+n)], &h) {
			return nil, ErrShape
		}
		for j := range n {
			x, y, z := p.encode(&first, temp[3*j], temp[3*j+1], temp[3*j+2])
			p.base.core.words[2*(i+j)], p.base.core.words[2*(i+j)+1] = x, y
			p.base.lo[i+j] = z
		}
	}
	return p, nil
}

func (p *Ten) Bytes() int {
	return p.base.Bytes() + 2*(len(p.meta)+len(p.left)+len(p.right))
}
func (p *Ten) WorkLen4() int { return p.base.WorkLen4() }

func (p *Ten) row(i int) [3]uint32 {
	x, y := p.base.core.words[i*2], p.base.core.words[i*2+1]
	a, b, c := p.digits(x & 0x7ffff)
	p0, p1 := x>>19&63|a&15<<6, x>>25&63|a>>4&15<<6
	p2, p3 := y&63|a>>8<<6, y>>6&63|b<<6
	p4, p5 := y>>12&63|c&31<<6, y>>18&63|c>>5<<6
	s := p.base.singles(y>>24|x>>31<<8, p.base.lo[i])
	return [3]uint32{p0 | p2<<10 | p3<<21, p1 | p4<<10 | p5<<21, s}
}

func (p *Ten) Mul4(dst []int32, b []int8, work []uint32) error {
	if p == nil || len(p.base.lo) == 0 || len(dst) != 4*len(p.base.lo) || len(b) != 512 || len(work) < p.WorkLen4() {
		return ErrShape
	}
	native := quotaNative(b, work)
	p.base.core.fill(work, b, native)
	if native {
		tenRows(&dst[0], &b[0], &p.base.core.words[0], &work[0], len(p.base.lo), &p.base.lo[0], &p.meta[0], &p.left[0], &p.right[0], &p.base.upper[0])
	} else {
		for i := range p.base.lo {
			row := p.row(i)
			q := Quota{words: row[:], pairs: 6}
			q.scalar(dst[i*4:i*4+4], b, work)
		}
	}
	return nil
}
