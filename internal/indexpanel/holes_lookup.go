//go:build !armprobe || widthprobe

package indexpanel

import "math/bits"

// LookupHoles shares five bits between the physical index of the first
// triple and an index into a fixed list of partners. The list can name
// either individual triples or consecutive four-triple blocks.
type LookupHoles struct {
	h      Holes
	blocks bool
}

type lookupInverse struct {
	holeCodes
	second [31][836]uint16
	blocks bool
}

func (q *lookupInverse) init(p *LookupHoles) {
	q.blocks = p.blocks
	for i, v := range p.h.recipes {
		q.index[v] = uint16(i + 1)
	}
	if q.blocks {
		for i, v := range blockSecond {
			if i&31 != 31 {
				q.second[i&31][v] = uint16((i >> 5) + 1)
			}
		}
		return
	}
	for i, v := range lookupSecond {
		// Zero-padded positions point to recipe zero. Using one of them
		// is safe exactly when the two recovered triples form the row.
		q.second[i>>8][v] = uint16((i & 255) + 1)
	}
}

func (q *lookupInverse) selectPair(s, t int) (int, bool) {
	if q.blocks {
		if s >= 496 {
			return 0, false
		}
		v := int(q.second[s>>4][t>>2]) - 1
		return s | v<<9 | (t&3)<<15, v >= 0
	}
	if s >= 512 || s&31 >= 31 {
		return 0, false
	}
	v := int(q.second[s&31][t]) - 1
	return s<<8 | v, v >= 0
}

func (q *lookupInverse) code(mask uint32) int {
	var holes [6]int
	for j := range holes {
		holes[j] = bits.TrailingZeros32(mask)
		mask &= mask - 1
	}
	for j := 1; j < 5; j++ {
		for k := j + 1; k < 6; k++ {
			s := int(q.index[holeKey(holes[0], holes[j], holes[k])]) - 1
			if s < 0 {
				continue
			}
			y := uint16(0)
			for i := 1; i < 6; i++ {
				if i != j && i != k {
					y = y<<5 | uint16(holes[i])
				}
			}
			t := int(q.index[y]) - 1
			if t < 0 {
				continue
			}
			if v, ok := q.selectPair(s, t); ok {
				return v
			}
			if v, ok := q.selectPair(t, s); ok {
				return v
			}
		}
	}
	panic("missing 17-bit lookup partner")
}

func PackLookupHoles(cols []byte, m, k int) (*LookupHoles, error) {
	return packLookupHoles(cols, m, k, false)
}

func PackBlockHoles(cols []byte, m, k int) (*LookupHoles, error) {
	return packLookupHoles(cols, m, k, true)
}

func packLookupHoles(cols []byte, m, k int, blocks bool) (*LookupHoles, error) {
	active, index, err := activeMap(cols, m, k, 16, 22)
	size := projectionBytes(m, 17)
	if err != nil || len(active) != 22 || size < 0 {
		return nil, ErrShape
	}
	p := &LookupHoles{h: Holes{m: m, k: k, active: active, data: make([]byte, size), recipes: lookupRecipes[:]}}
	if blocks {
		p.h.recipes = blockRecipes[:]
		p.blocks = true
	}
	var q lookupInverse
	q.init(p)
	for i := range m {
		mask := uint32(1<<22) - 1
		for _, c := range cols[16*i : 16*i+16] {
			mask &^= 1 << index[c]
		}
		v := q.code(mask) << (i & 7)
		b := p.h.data[17*i>>3:]
		b[0] |= byte(v)
		b[1], b[2] = byte(v>>8), byte(v>>16)
	}
	return p, nil
}

func (p *LookupHoles) row(i int) (int, int) {
	word := holeWord17(p.h.data, i)
	if p.blocks {
		return word & 511, 4*int(blockSecond[word>>4&2047]) + word>>15
	}
	return word >> 8, int(lookupSecond[word&8191])
}

func (p *LookupHoles) Bytes() int {
	if p.blocks {
		return p.h.Bytes() + len(blockSecond)
	}
	return p.h.Bytes() + 2*len(lookupSecond)
}
func (p *LookupHoles) WorkLen4() int {
	if p.h.six {
		return p.h.WorkLen4() + 1
	}
	return p.h.WorkLen4()
}
func (p *LookupHoles) Digits() *LookupHoles { q := *p; q.h.six = true; return &q }

func (p *LookupHoles) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.h.m < 1 || len(dst) != 4*p.h.m || len(b) != 4*p.h.k || len(w) < p.WorkLen4() {
		return ErrShape
	}
	var carry int64
	if p.h.six {
		carry = p.h.digitTable(b, w)
	} else {
		p.h.laneTable(b, w)
	}
	done := p.scan(dst, w, carry)
	for i := done; i < p.h.m; i++ {
		s, t := p.row(i)
		if p.h.six {
			phaseOutput(dst, i, phaseGet(w, s)+phaseGet(w, t)+carry)
		} else {
			x, y := roundEntry(w, s), roundEntry(w, t)
			for j := range 4 {
				dst[4*i+j] = (int32(int16(x)) + int32(int16(y))) >> 1
				x >>= 16
				y >>= 16
			}
		}
	}
	return nil
}
