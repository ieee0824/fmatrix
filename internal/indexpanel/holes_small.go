//go:build !armprobe || widthprobe

package indexpanel

// SmallHoles is a portable, fixed 17-bit scan over a 22-column union.
// The 72- and 114-byte decoders select the same partition with different
// table orders. OrbitPortable controls for the row implementation.
type SmallHoles struct {
	h     Holes
	style int
}

const (
	byShape17 = iota
	byFirst17
	byOrbit17
)

func (p *TightHoles) OrbitPortable() *SmallHoles {
	if p == nil || p.width != 17 {
		return nil
	}
	return &SmallHoles{h: p.h, style: byOrbit17}
}

func (p *SmallHoles) Bytes() int {
	size := p.h.Bytes()
	switch p.style {
	case byShape17:
		return size + len(pairHints17)
	case byFirst17:
		return size + len(directHints17)
	default:
		return size + 2*len(orbitWords)
	}
}
func (p *SmallHoles) WorkLen4() int       { return p.h.WorkLen4() }
func (p *SmallHoles) Digits() *SmallHoles { q := *p; q.h.six = true; return &q }

func wrap11(x int) int {
	if x >= 11 {
		x -= 11
	}
	return x
}

func double17(a, c, side int) int {
	return 2*(10*c+wrap11(a+10-c)) + side
}

func ahead17(rank int) (int, int) {
	a := rank / 5
	return a, wrap11(a + 1 + rank%5)
}

func colorRank17(hint byte, phase, sides int) int {
	idx := int(hint) + 7*phase
	if idx >= 77 {
		idx -= 77
	}
	return 220 + 8*idx + sides
}

func shapeRow17(v int) (int, int) {
	if v&65536 != 0 {
		id := v >> 11 & 31
		y := v >> 4 & 127
		return 2*y + v&1, colorRank17(pairHints17[84+id], y/10, v>>1&7)
	}
	if v < 42<<10 {
		i, rot := (v>>10)*2, v>>6&15
		return colorRank17(pairHints17[i], rot, v&7), colorRank17(pairHints17[i+1], rot, v>>3&7)
	}
	if v >= 48<<10 {
		a, b := ahead17(v >> 8 & 63)
		c, d := ahead17(v >> 2 & 63)
		return double17(a, c, v&1), double17(b, d, v>>1&1)
	}
	a, b, c := v&15, v>>4&15, v>>8&15
	return double17(a, c, 0), double17(b, c, 1)
}

func directColor17(hint byte, phase, sides int) int {
	return 220 + 8*(11*int(hint>>4)+wrap11(phase+int(hint&15))) + sides
}

func directStart17(d int) int {
	switch d {
	case 5:
		return 15
	case 6:
		return 12
	}
	j := 3 * (d - 1)
	if d >= 8 {
		j++
	}
	return j
}

func directChoices17(p, k int) (int, int) {
	n := 5 - p
	if k < 3*n {
		u, v := 1+k/3, 1+k%3
		if v >= p {
			v++
		}
		if v >= p+u {
			v++
		}
		return u, v
	}
	k -= 3 * n
	u, v := 1+n+k/4, 1+k%4
	if v >= p {
		v++
	}
	return u, v
}

// Only called on selectors emitted by the packer. In particular, the
// unused gaps in the 30 cyclic four-color hints cannot be referenced.
func firstRow17(word int) (int, int) {
	s, v := word&511, word>>9
	if s >= 220 {
		id := (s - 220) >> 3
		offset := 0
		switch id / 11 {
		case 1:
			offset = 19
		case 2:
			offset = 29
		}
		return s, directColor17(directHints17[offset+v/8], id%11, v&7)
	}
	c, d := s/20, s/2%10+1
	p := min(d, 11-d)
	bound := 2 * (15 + p)
	if v >= bound+10-d {
		j := v/8 - 2 + directStart17(d)
		if j >= 30 {
			j -= 30
		}
		return s, directColor17(directHints17[42+j], c, v&7)
	}
	a := wrap11(c + d)
	if v >= bound {
		return s, double17(a+1+v-bound, c, 1)
	}
	u, z := directChoices17(p, v/2)
	if d > 5 {
		u, z = z, u
	}
	return s, double17(wrap11(a+u), wrap11(c+z), v&1)
}

func holeWord17(data []byte, i int) int {
	pos := 17 * i
	b := data[pos>>3:]
	v := int(b[0]) | int(b[1])<<8 | int(b[2])<<16
	return v >> (pos & 7) & 131071
}

func (p *SmallHoles) row(i int) (int, int) {
	word := holeWord17(p.h.data, i)
	switch p.style {
	case byShape17:
		return shapeRow17(word)
	case byFirst17:
		return firstRow17(word)
	default:
		return orbitRow(word)
	}
}

func (p *SmallHoles) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.h.m < 1 || len(dst) != 4*p.h.m || len(b) != 4*p.h.k || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if p.h.six {
		carry := p.h.digitTable(b, w)
		for i := range p.h.m {
			s, t := p.row(i)
			phaseOutput(dst, i, phaseGet(w, s)+phaseGet(w, t)+carry)
		}
		return nil
	}
	p.h.laneTable(b, w)
	for i := range p.h.m {
		s, t := p.row(i)
		x, y := roundEntry(w, s), roundEntry(w, t)
		for j := range 4 {
			dst[4*i+j] = (int32(int16(x)) + int32(int16(y))) >> 1
			x >>= 16
			y >>= 16
		}
	}
	return nil
}
