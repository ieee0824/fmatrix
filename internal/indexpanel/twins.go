//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe)

package indexpanel

import (
	"encoding/binary"
	"math/bits"

	"fmatrix/internal/coindex"
)

type TwinMode byte

const (
	TwinFast4 TwinMode = iota
	TwinFast8
	TwinTight
	TwinPair
	TwinGreedy
	TwinBound
	TwinMatch
	TwinRent
)

// TwinPlan uses one byte per output row and surviving group. The
// descriptor holds two independent 4-bit source group numbers. Equal
// numbers identify a single byte. All rows have the same encoded length.
type TwinPlan struct {
	full *BinaryLUT
	m    int
	data []byte
}

func twinKey(row []byte, a, b int) int {
	if a == b {
		return int(row[a])
	}
	return int(row[a]) | int(row[b])<<8
}

type twinSet [2048]uint32

// Stop after the first impossible key. At most 8 KiB for all 16-bit
// numbers; a singleton only needs the first eight words.
func (s *twinSet) fill(rows []byte, a, b int) int {
	if a == b {
		clear(s[:8])
	} else {
		clear(s[:])
	}
	n := 0
	for len(rows) > 0 {
		v := twinKey(rows, a, b)
		block, bit := v>>5, uint32(1)<<(v&31)
		if s[block]&bit == 0 {
			s[block] |= bit
			n++
			if n > 256 {
				break
			}
		}
		rows = rows[16:]
	}
	return n
}

// Rank in unsigned key order. Only called on a complete set.
func (s *twinSet) emit(rows, dst []byte, stride, a, b, base int, masks []byte) int {
	var starts [2048]uint16
	limit := len(s)
	if a == b {
		limit = 8
	}
	t, at := 0, 0
	for i, w := range s[:limit] {
		starts[i] = uint16(t)
		for ; w != 0; w &= w - 1 {
			x := 32*i + bits.TrailingZeros32(w)
			masks[at] = byte(x)
			at++
			if a != b {
				masks[at] = byte(x >> 8)
				at++
			}
			t++
		}
	}
	for i := 0; len(rows) > 0; i += stride {
		v := twinKey(rows, a, b)
		u := uint32(1)<<(v&31) - 1
		dst[i] = byte(base + int(starts[v>>5]) + bits.OnesCount32(s[v>>5]&u))
		rows = rows[16:]
	}
	return at
}

func (s *twinSet) choose(rows []byte, m int, mode TwinMode) coindex.Result {
	if mode == TwinGreedy {
		var r coindex.Result
		mask := uint16(65535)
		for mask != 0 {
			i := bits.TrailingZeros16(mask)
			mask &= mask - 1
			j := i
			for rem := mask; rem != 0; rem &= rem - 1 {
				y := bits.TrailingZeros16(rem)
				if s.fill(rows, i, y) <= 256 {
					j = y
					mask &^= 1 << j
					break
				}
			}
			r.Groups[r.Count] = coindex.Group{A: uint8(i), B: uint8(j)}
			r.Count++
		}
		return r
	}
	var c coindex.Costs
	for i := range 16 {
		c[i][i] = uint16(s.fill(rows, i, i))
	}
	for i := range 16 {
		for j := i + 1; j < 16; j++ {
			if mode == TwinBound {
				c[i][j] = uint16(min(257, int(c[i][i])*int(c[j][j])))
			} else {
				c[i][j] = uint16(s.fill(rows, i, j))
			}
		}
	}
	price := coindex.MinGroups
	if mode == TwinRent {
		price = min(price, (m+7)/8)
	}
	r, _ := coindex.Solve(&c, 16, price)
	return r
}

func PackTwins(a []int8, m, k int, mode TwinMode) (*TwinPlan, error) {
	if k != 128 || mode > TwinRent {
		return nil, ErrShape
	}
	p := &TwinPlan{m: m}
	if mode == TwinTight || mode == TwinPair {
		kind := StripTight
		if mode == TwinPair {
			kind = StripPair
		}
		d, err := PackStrips(a, m, k, kind)
		if err != nil {
			return nil, err
		}
		p.data = d.data
		ng := d.Groups()
		for i := range ng {
			at := stripHeader + 3*i
			x := p.data[at]
			if ng == 8 {
				p.data[at] = 2*x | (2*x+1)<<4
			} else {
				p.data[at] = x | x<<4
			}
		}
		return p, nil
	}
	width := 8
	if mode == TwinFast4 {
		width = 4
	}
	src, err := PackBinaryLUT(a, m, k, width)
	if err != nil {
		return nil, err
	}
	if mode == TwinFast4 || mode == TwinFast8 {
		p.full = src
		return p, nil
	}
	var seen twinSet
	r := seen.choose(src.rows, m, mode)
	groups := r.Count
	if groups < 8 || groups > 16 {
		return nil, ErrShape
	}
	header := stripHeader + 3*groups
	end := header
	var sizes [16]int
	for i, g := range r.Groups[:groups] {
		q := seen.fill(src.rows, int(g.A), int(g.B))
		if q > 256 {
			return nil, ErrShape
		}
		sizes[i] = q
		end += q
		if g.A != g.B {
			end += q
		}
	}
	order := stripChoose(sizes[:groups], StripWeave)
	p.data = make([]byte, end+m*groups)
	p.data[0] = byte(groups)
	binary.LittleEndian.PutUint16(p.data[1:], uint16(order.step))
	binary.LittleEndian.PutUint16(p.data[3:], uint16(order.end))
	at := header
	for j, g := range order.ids[:groups] {
		x := r.Groups[g]
		pos := stripHeader + 3*j
		p.data[pos], p.data[pos+1], p.data[pos+2] = x.A|x.B<<4, order.offsets[j], byte(sizes[g]-1)
		i, h := int(x.A), int(x.B)
		seen.fill(src.rows, i, h)
		at += seen.emit(src.rows, p.data[end+j:], groups, i, h, int(order.offsets[j]), p.data[at:end])
	}
	if at != end {
		return nil, ErrShape
	}
	return p, nil
}

func (p *TwinPlan) Groups() int {
	if p.full != nil {
		return 128 / p.full.width
	}
	return int(p.data[0])
}
func (p *TwinPlan) Bytes() int {
	if p.full != nil {
		return p.full.Bytes()
	}
	return len(p.data)
}
func (p *TwinPlan) scratch() int {
	if p.Groups() == 16 {
		return 64
	}
	return 128
}
func (p *TwinPlan) WorkLen4() int {
	if p.full != nil {
		return p.full.WorkLen4()
	}
	return p.scratch() + 2*int(binary.LittleEndian.Uint16(p.data[3:]))
}

func (p *TwinPlan) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m < 1 || len(dst) != p.m*4 || len(b) != 512 || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if p.nativeTwins(dst, b, w) {
		return nil
	}
	if p.full != nil {
		return p.full.Mul4(dst, b, w)
	}
	ng, s := p.Groups(), p.scratch()
	step := int(binary.LittleEndian.Uint16(p.data[1:]))
	tmp, w := w[:s:s], w[s:]
	at := stripHeader + 3*ng
	for j := range ng {
		pos := stripHeader + 3*j
		g, off, n := p.data[pos], int(p.data[pos+1]), 1+int(p.data[pos+2])
		size := 1
		if g&15 != g>>4 {
			size = 2
		}
		for h := range 2 * size {
			base := 8*int(g>>(4*(h/2))&15) + 4*(h%2)
			var terms [4]uint64
			for k := range 4 {
				terms[k] = codeInput(b, base+k, false)
			}
			roundBlockGo(tmp[h*32:], 0, terms[:], false)
		}
		for i := range n {
			var q uint64
			for h := range size {
				key := int(p.data[at])
				at++
				q = roundAdd(q, roundEntry(tmp, h*32+(key&15)), false)
				q = roundAdd(q, roundEntry(tmp, h*32+16+(key>>4)), false)
			}
			putRoundEntry(w, j*step+off+i, q)
		}
	}
	for i := range p.m {
		var q uint64
		for j, v := range p.data[at : at+ng] {
			q = roundAdd(q, roundEntry(w, j*step+int(v)), false)
		}
		projectStore(dst[4*i:], q)
		at += ng
	}
	return nil
}
