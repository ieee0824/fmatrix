//go:build !armprobe || widthprobe

package indexpanel

// ScaledHoles recovers both indices with one 32-bit multiply-add and
// two bit slices. The 11 sectors have stride 93 with 76 live entries.
// Spaces are charged to both the recipe and the numerical tables.
type ScaledHoles struct {
	h    Holes
	desc []uint32
	fast bool
}

const (
	scale7 uint32 = 5952 + 5958<<16
	scale6 uint32 = 93 + 381300<<10
)

// PackScaledHoles preserves every ordered pair of the orbit layout.
// fast selects the longer descriptor table, with one fewer instruction
// per row on arm64. No relative speed is implied.
func PackScaledHoles(cols []byte, m, k int, fast bool) (*ScaledHoles, error) {
	q, err := PackTightHoles(cols, m, k, 17)
	if err != nil {
		return nil, err
	}
	p := &ScaledHoles{h: q.h, fast: fast}
	p.h.recipes = make([]uint16, 1006)
	for i := range p.h.recipes {
		p.h.recipes[i] = holeKey(noPoint, noPoint, noPoint)
	}
	for j, v := range q.h.recipes {
		p.h.recipes[93*(j/76)+j%76] = v
	}
	count := len(orbitWords)
	if fast {
		count *= 2
	}
	p.desc = make([]uint32, count)
	for i, d := range orbitWords {
		s, t := 2*uint32(d&63), uint32(d>>6)
		a, b := t/76, t%76
		if fast {
			z := 381300*((11-a)%11) + (s << 12) + 32
			p.desc[2*i] = (z << 10) + b + 7
			p.desc[2*i+1] = p.desc[2*i] + (1 << 22)
		} else {
			p.desc[i] = (5958*a+64*b)<<16 + 64*(s+1)
		}
	}
	// Reuse the freshly packed stream. The low and high neighboring
	// bits in each three-byte window belong to other rows.
	for i := range m {
		v := holeWord17(p.h.data, i)
		r, id, g, side := v>>13, v>>4&511, v>>1&7, v&1
		var code int
		if fast {
			a := int(orbitWords[id]>>6) / 76
			t := (r+a)%11 + 11*(7-g)
			code = 2*id | side | t<<10
		} else {
			t := r + 11*(1-side)
			code = id | t<<9 | g<<14
		}
		diff := (v ^ code) << (i & 7)
		b := p.h.data[(17*i)>>3:]
		b[0] ^= byte(diff)
		b[1] ^= byte(diff >> 8)
		b[2] ^= byte(diff >> 16)
	}
	return p, nil
}

func (p *ScaledHoles) row(i int) (int, int) {
	w := uint32(holeWord17(p.h.data, i))
	if p.fast {
		v := p.desc[w&1023] + (w>>10)*scale6
		return int(v >> 22), int(v & 1023)
	}
	v := p.desc[w&511] + (w>>9&31)*scale7
	return int(v >> 6 & 1023), int((v >> 22) + (w >> 14))
}

func (p *ScaledHoles) Bytes() int { return p.h.Bytes() + 4*len(p.desc) }
func (p *ScaledHoles) WorkLen4() int {
	if p.h.six {
		return p.h.WorkLen4() + 1
	}
	return p.h.WorkLen4()
}
func (p *ScaledHoles) Digits() *ScaledHoles { q := *p; q.h.six = true; return &q }

func (p *ScaledHoles) Mul4(dst []int32, b []int8, w []uint32) error {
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
