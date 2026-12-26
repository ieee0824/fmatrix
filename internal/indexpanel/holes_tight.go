//go:build !armprobe || widthprobe

package indexpanel

import (
	"encoding/binary"
	"math/bits"
)

// TightHoles stores 17 to 20 or 24 bits per row. Widths 19, 20 and
// 24 share the identical table and ordered references. No tail padding.
type TightHoles struct {
	h     Holes
	width int
}

func side22(x, y, z int) int {
	// Points 6..9 all have color 2. Each other color occurs 3 times.
	color := func(i int) int {
		if i > 6 {
			i--
		}
		return i / 3
	}
	a, b, c := color(x), color(y), color(z)
	if a == c {
		return 1
	}
	switch 100*a + 10*b + c {
	case 15, 14, 123, 45, 26, 136, 156, 356,
		1, 2, 3, 4, 5, 112, 113, 116, 122, 223, 224, 225,
		133, 334, 335, 336, 144, 344, 445, 155, 355, 455, 166, 366, 466:
		return 1
	case 345, 245, 23, 46, 246:
		return 2
	}
	if a == b || b == c {
		return 2
	}
	return 0
}

func enumerate22(c *holeCodes) []uint16 {
	recipes := make([]uint16, 856)
	next := [3]int{0, 0, 511}
	for z := 2; z < 22; z++ {
		for y := 1; y < z; y++ {
			for x := 0; x < y; x++ {
				side := side22(x, y, z)
				if side == 0 {
					continue
				}
				i := next[side]
				next[side]++
				key := holeKey(x, y, z)
				c.index[key] = uint16(i + 1)
				recipes[i] = key
			}
		}
	}
	if next[1] != 511 || next[2] != len(recipes) {
		panic("22-column palette")
	}
	return recipes
}

// Try all ten partitions and either orientation. For fixed windows
// min(a,b) is an admissible first ID whenever either orientation works.
func code22(h *[6]int, c *holeCodes, width int, orbit *orbitInverse) int {
	for j := 1; j < 5; j++ {
		for k := j + 1; k < 6; k++ {
			a := int(c.index[holeKey(h[0], h[j], h[k])]) - 1
			if a < 0 {
				continue
			}
			var other [3]int
			t := 0
			for z := 1; z < 6; z++ {
				if z != j && z != k {
					other[t] = h[z]
					t++
				}
			}
			b := int(c.index[holeKey(other[0], other[1], other[2])]) - 1
			if b < 0 {
				continue
			}
			lo, hi := min(a, b), max(a, b)
			switch width {
			case 17:
				if word, ok := orbit.find(a, b); ok {
					return word
				}
				if word, ok := orbit.find(b, a); ok {
					return word
				}
			case 18:
				if lo < 512 && hi >= 339 {
					return lo | (hi-339)<<9
				}
			default:
				if lo < 511 {
					return lo | hi<<(width/2)
				}
			}
		}
	}
	panic("missing 22-column split")
}

func PackTightHoles(cols []byte, m, k, width int) (*TightHoles, error) {
	if (width < 17 || width > 20) && width != 24 {
		return nil, ErrShape
	}
	live, index, err := activeMap(cols, m, k, 16, 22)
	if err != nil || len(live) != 22 {
		return nil, ErrShape
	}
	size := projectionBytes(m, width)
	if size < 0 {
		return nil, ErrShape
	}
	p := &TightHoles{width: width}
	var c holeCodes
	p.h = Holes{m: m, k: k, active: live, data: make([]byte, size)}
	var rotor *orbitInverse
	switch width {
	case 17:
		rotor = new(orbitInverse)
		p.h.recipes = rotor.tables(&c)
	case 18:
		p.h.recipes = windows18(&c)
		p.h.second = 339
	default:
		p.h.recipes = enumerate22(&c)
	}
	var acc uint64
	at, shift := 0, 0
	for i := 0; i < m; i++ {
		mask := uint32(1<<22) - 1
		for _, x := range cols[i*16 : i*16+16] {
			mask &^= 1 << index[x]
		}
		var h [6]int
		for j := range h {
			h[j] = bits.TrailingZeros32(mask)
			mask &= mask - 1
		}
		acc |= uint64(code22(&h, &c, width, rotor)) << shift
		shift += width
		if shift >= 32 {
			binary.LittleEndian.PutUint32(p.h.data[at:], uint32(acc))
			acc >>= 32
			at += 4
			shift -= 32
		}
	}
	for ; at < size; at++ {
		p.h.data[at] = byte(acc)
		acc >>= 8
	}
	return p, nil
}

func (p *TightHoles) row(i int) (int, int) {
	start := p.width * i
	at := start >> 3
	v := uint32(p.h.data[at]) | uint32(p.h.data[at+1])<<8 | uint32(p.h.data[at+2])<<16
	if start&7+p.width > 24 {
		v |= uint32(p.h.data[at+3]) << 24
	}
	v >>= start & 7
	if p.width == 17 {
		return orbitRow(int(v))
	}
	w := p.width / 2
	return int(v & (1<<w - 1)), p.h.second + int((v>>w)&(1<<(p.width-w)-1))
}

func (p *TightHoles) Bytes() int {
	if p.width == 17 {
		return p.h.Bytes() + 2*len(orbitWords)
	}
	return p.h.Bytes()
}
func (p *TightHoles) WorkLen4() int {
	// Either operand of an orbit split can be the last entry.
	// Reserve one word so native 64-bit reads never run past it.
	if p.width == 17 && p.h.six {
		return p.h.WorkLen4() + 1
	}
	return p.h.WorkLen4()
}
func (p *TightHoles) Digits() *TightHoles { q := *p; q.h.six = true; return &q }

func (p *TightHoles) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.h.m < 1 || len(dst) != 4*p.h.m || len(b) != 4*p.h.k || len(w) < p.WorkLen4() {
		return ErrShape
	}
	var carry int64
	if p.h.six {
		carry = p.h.digitTable(b, w)
	} else {
		p.h.laneTable(b, w)
	}
	done := p.tightNative(dst, w, carry)
	for i := done; i < p.h.m; i++ {
		u, v := p.row(i)
		if p.h.six {
			phaseOutput(dst, i, phaseGet(w, u)+phaseGet(w, v)+carry)
		} else {
			x, y := roundEntry(w, u), roundEntry(w, v)
			for j := range 4 {
				dst[4*i+j] = (int32(int16(x)) + int32(int16(y))) >> 1
				x >>= 16
				y >>= 16
			}
		}
	}
	return nil
}
