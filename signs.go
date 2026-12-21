package fmatrix

import (
	"encoding/binary"
	"math"
	"math/bits"
	"slices"
)

// Signs stores two matrices with entries in {-1,+0,+1} exactly. Bit one
// indicates a negative sign or, in a separate mask, a zero. The immutable
// representation includes the information to recover the original order.
type Signs struct {
	m, k, n                     int
	words, masks, mixed, header int
	data                        []uint32
}

// PackTernary stores a full sign plane and a full zero plane for each
// row of A and column of B. It is the unpermuted baseline for PackSigns.
func PackTernary(a, b []float32, m, k, n int) (*Signs, bool) {
	return packSigns(a, b, m, k, n, false)
}

// PackSigns uses one common permutation of the inner dimension to cluster
// all coordinates where either operand can be zero. A short zero mask
// occupies spare bits in the last sign word. No values are rounded.
func PackSigns(a, b []float32, m, k, n int) (*Signs, bool) {
	return packSigns(a, b, m, k, n, true)
}

func packSigns(a, b []float32, m, k, n int, compact bool) (*Signs, bool) {
	if min(m, k, n) <= 0 || max(m, k, n) > 8192 || !shape(a, m, k) || !shape(b, k, n) {
		return nil, false
	}
	words := (k + 31) / 32
	// A single bit per coordinate lets the receiver invert the stable
	// partition, even if a coordinate is zero throughout both operands.
	mixed := make([]uint32, words)
	valid := func(x float32, l int) bool {
		switch math.Float32bits(x) {
		case 0:
			mixed[l>>5] |= 1 << uint(l&31)
		case 0x3f800000, 0xbf800000:
		default:
			return false
		}
		return true
	}
	for i := range m {
		for l, x := range a[i*k : (i+1)*k] {
			if !valid(x, l) {
				return nil, false
			}
		}
	}
	for l := range k {
		for _, x := range b[l*n : (l+1)*n] {
			if !valid(x, l) {
				return nil, false
			}
		}
	}
	p := &Signs{m: m, k: k, n: n, words: words, masks: words, mixed: k}
	if compact {
		p.header = 1 + words
		p.mixed = 0
		for _, w := range mixed {
			p.mixed += bits.OnesCount32(w)
		}
		p.masks = (p.mixed + 31) / 32
		if p.mixed <= 32*words-k {
			p.masks = 0
		}
	}
	stride := words + p.masks
	p.data = make([]uint32, p.header+stride*(m+n))
	if compact {
		p.data[0] = uint32(p.mixed)
		copy(p.data[1:], mixed)
	}
	p.visit(func(l, idx int) {
		place := func(v []uint32, x float32) {
			if x < 0 {
				v[idx/32] |= 1 << uint(idx&31)
			}
			if x == 0 {
				if p.masks == 0 {
					v[words-1] |= 1 << uint(k-32*(words-1)+idx)
				} else {
					v[words+idx/32] |= 1 << uint(idx&31)
				}
			}
		}
		for i := range m {
			place(p.data[p.header+i*stride:], a[i*k+l])
		}
		for j := range n {
			place(p.data[p.header+(m+j)*stride:], b[l*n+j])
		}
	})
	return p, true
}

func (p *Signs) visit(f func(original, position int)) {
	mixed, plain := 0, p.mixed
	for l := range p.k {
		if p.header == 0 || p.data[1+l/32]>>uint(l&31)&1 != 0 {
			f(l, mixed)
			mixed++
		} else {
			f(l, plain)
			plain++
		}
	}
}

// Bytes counts all messages' data words, including shared permutation bits.
func (p *Signs) Bytes() int { return 4 * len(p.data) }

// LeftBytes counts only the per-row records of A, excluding common metadata.
func (p *Signs) LeftBytes() int { return 4 * p.m * (p.words + p.masks) }

// Mixed returns the number of depth positions with explicit zero flags.
func (p *Signs) Mixed() int { return p.mixed }

// AppendTo appends the wire representation. Use mode 26 for PackTernary
// and mode 27 for PackSigns on the Pi.
func (p *Signs) AppendTo(dst []byte) []byte {
	dst = slices.Grow(dst, p.Bytes())
	for _, w := range p.data {
		dst = binary.LittleEndian.AppendUint32(dst, w)
	}
	return dst
}

func (p *Signs) zeros(row []uint32, z int) uint32 {
	if p.masks == 0 {
		if z != 0 {
			return 0
		}
		return row[p.words-1] >> uint(p.k-32*(p.words-1))
	}
	if z >= p.masks {
		return 0
	}
	return row[p.words+z]
}

// Unpack reconstructs both inputs exactly. Neither slice may overlap the other.
func (p *Signs) Unpack(a, b []float32) {
	if !shape(a, p.m, p.k) || !shape(b, p.k, p.n) {
		panic("fmatrix: invalid Signs destination")
	}
	stride := p.words + p.masks
	p.visit(func(l, idx int) {
		at := func(i int) float32 {
			row := p.data[p.header+i*stride:]
			mask := uint32(1) << uint(idx&31)
			if p.zeros(row, idx/32)&mask != 0 {
				return 0
			}
			if row[idx/32]&mask != 0 {
				return -1
			}
			return 1
		}
		for i := range p.m {
			a[i*p.k+l] = at(i)
		}
		for j := range p.n {
			b[l*p.n+j] = at(p.m + j)
		}
	})
}

// Mul writes C=AB with no expansion. A zero on either side removes one
// contribution. An opposite-sign pair of nonzero values removes two.
func (p *Signs) Mul(c []float32) {
	if !shape(c, p.m, p.n) {
		panic("fmatrix: invalid Signs product")
	}
	stride := p.words + p.masks
	rows := p.data[p.header:]
	first := p.signTiles(c, rows)
	if first == p.n {
		return
	}
	last := uint32(0xffffffff) >> uint(32*p.words-p.k)
	for i := range p.m {
		a := rows[i*stride:]
		for j := first; j < p.n; j++ {
			b := rows[(p.m+j)*stride:]
			sum := p.k
			for w := range p.words {
				missing := p.zeros(a, w) | p.zeros(b, w)
				d := (a[w] ^ b[w]) &^ missing
				if w == p.words-1 {
					d &= last
				}
				sum -= bits.OnesCount32(missing) + 2*bits.OnesCount32(d)
			}
			c[i*p.n+j] = float32(sum)
		}
	}
}
