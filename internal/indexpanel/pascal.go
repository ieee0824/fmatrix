//go:build !armprobe || (colexprobe && pascalprobe)

package indexpanel

import (
	"math/bits"

	"fmatrix/internal/pascaltable"
)

// PascalMode prices one contiguous output run in table words.
// PascalMask8 rebuilds the first selected sum for every leaf instead
// of carrying the fixed high prefix.
type PascalMode uint8

const (
	Pascal2 PascalMode = iota + 1
	Pascal4
	Pascal8
	Pascal16
	PascalMask8
)

type PascalPlan struct {
	n, k, m, words, seeds, depth int
	low                          []uint16
	reverse                      []byte
	high, first                  []uint32
}

func PackPascal(left []int8, m, n int, mode PascalMode) (*PascalPlan, error) {
	return NewPascal(n, colexWeight(left, m, n), mode)
}

// NewPascal compiles the bounded ARM tape. This is a smaller domain
// than the mathematical package; validate every encoded field below.
// A low command carries a 10-bit word index or count, a 5-bit input
// index and one bit indicating a new layer.
func NewPascal(n, k int, mode PascalMode) (*PascalPlan, error) {
	if n < 8 || n > colexLimit || k < 3 || 2*k > n || mode < Pascal2 || mode > PascalMask8 {
		return nil, ErrShape
	}
	m := colexBinomial(n, k)
	if m > 16384 {
		return nil, ErrShape
	}
	gamma := uint64(1) << mode
	if mode == PascalMask8 {
		gamma = 8
	}
	v := pascaltable.Linear(n, k, 1, gamma)
	q := pascaltable.Compile(n, k, v)
	if q == nil || v.Words > 1024 || v.Runs > uint64(m) || q.Seeds() < 2 {
		return nil, ErrShape
	}
	p := &PascalPlan{n: n, k: k, m: m, words: int(v.Words), seeds: q.Seeds(), high: make([]uint32, int(v.Runs))}
	nlow := 0
	for i := 2; i < len(v.End) && v.End[i] != 0; i++ {
		nlow += 1 + int(v.End[i])
	}
	p.low = make([]uint16, 0, nlow)
	src := -1
	if !q.Extensions(func(x pascaltable.Extension) bool {
		if x.Count >= 1024 || x.Dst >= 1024 || x.Add >= 32 || x.Remove >= 32 {
			return false
		}
		if int(x.Src) != src {
			src = int(x.Src)
			p.low = append(p.low, 1<<15|uint16(x.Dst)|uint16(x.Remove)<<10)
		}
		p.low = append(p.low, uint16(x.Count)|uint16(x.Add)<<10)
		return true
	}) || len(p.low) != nlow {
		return nil, ErrShape
	}

	// d:3, column:5, base:10, count:10, correction:4. The top bit
	// of the correction selects the reversed read. Repeated reverse
	// corrections (width, level) only need a single byte each.
	var backward [8]byte
	var mask [8]uint32
	if mode == PascalMask8 {
		p.first = make([]uint32, len(p.high))
	}
	nback, j := 0, 0
	if !q.Blocks(func(r pascaltable.Block) bool {
		d, x, i := r.Depth, r.Add, r.Level()
		if d < 0 || d > 7 || i < 1 || i > 7 || r.Base >= 1024 || r.Count >= 1024 || r.Width > 31 || j >= len(p.high) {
			return false
		}
		if d == 0 {
			if j != 0 {
				return false
			}
			x = 0
		} else {
			if x < 0 || x >= n {
				return false
			}
			mask[d] = mask[d-1] | 1<<x
		}
		id := i
		if r.Reverse() {
			id = 8
			if p.first == nil {
				code := byte(r.Width<<3 | i)
				for id < 8+nback && backward[id-8] != code {
					id++
				}
				if id == 16 {
					return false
				}
				if id == 8+nback {
					backward[nback] = code
					nback++
				}
			}
		}
		p.depth = max(p.depth, d)
		p.high[j] = uint32(d|x<<3) | uint32(r.Base)<<8 | uint32(r.Count)<<18 | uint32(id)<<28
		if p.first != nil {
			p.first[j] = mask[d] | (uint32(1)<<r.Weight - 1)
		}
		j++
		return true
	}) || j != len(p.high) {
		return nil, ErrShape
	}
	if nback > 0 {
		p.reverse = make([]byte, nback)
		copy(p.reverse, backward[:nback])
	}
	return p, nil
}

// Three shape/mode bytes precede the retained command arrays. Sizes
// exclude Go headers and setup-only allocations as in ColexPlan.
func (p *PascalPlan) Bytes() int {
	return 3 + 2*len(p.low) + len(p.reverse) + 4*(len(p.high)+len(p.first))
}
func (p *PascalPlan) WorkLen4() int {
	if p.first != nil {
		return 2 * p.words
	}
	return 2 * (p.words + 8 + len(p.reverse) + p.depth + 1)
}
func (p *PascalPlan) Rows() int                                      { return p.m }
func (p *PascalPlan) Mul4(dst []int32, b []int8, w []uint32) error   { return p.mul(dst, b, w, true) }
func (p *PascalPlan) MulGo4(dst []int32, b []int8, w []uint32) error { return p.mul(dst, b, w, false) }

func (p *PascalPlan) mul(dst []int32, b []int8, w []uint32, native bool) error {
	if p == nil || p.m == 0 || len(dst) != 4*p.m || len(b) != 4*p.n || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if native && p.nativePascal(dst, b, w) {
		return nil
	}
	p.buildPascal(b, w)
	at := 0
	stack := p.words + 8 + len(p.reverse)
	for t, op := range p.high {
		pos := int(op >> 8 & 1023)
		count := int(op >> 18 & 1023)
		id := int(op >> 28)
		step := 1
		if id >= 8 {
			pos += count - 1
			step = -1
		}
		var add [4]int32
		if p.first != nil {
			for z := p.first[t]; z != 0; z &= z - 1 {
				x := bits.TrailingZeros32(z)
				for lane := range 4 {
					add[lane] += int32(b[4*x+lane])
				}
			}
			q := colexRead(w, pos)
			for lane := range 4 {
				add[lane] -= int32(step) * q[lane]
			}
		} else {
			d, x := int(op&7), int(op>>3&31)
			if d != 0 {
				add = colexRead(w, stack+d-1)
				for lane := range 4 {
					add[lane] += int32(b[4*x+lane])
				}
			}
			colexWrite(w, stack+d, add)
			q := colexRead(w, p.words+id)
			for lane := range 4 {
				add[lane] += q[lane]
			}
		}
		for range count {
			q := colexRead(w, pos)
			for lane := range 4 {
				dst[at+lane] = add[lane] + int32(step)*q[lane]
			}
			at += 4
			pos += step
		}
	}
	return nil
}

func (p *PascalPlan) buildPascal(b []int8, w []uint32) {
	src := p.words - p.seeds
	for i := range p.seeds {
		var v [4]int32
		for lane := range 4 {
			v[lane] = int32(b[4*i+lane])
		}
		colexWrite(w, src+i, v)
	}
	var pivots [4]int32
	if p.first == nil {
		colexWrite(w, p.words+1, pivots)
	}
	base, dst, level, y := src, src, 1, 0
	for _, cmd := range p.low {
		n, x := int(cmd&1023), int(cmd>>10&31)
		if cmd>>15 != 0 {
			level++
			src, base, dst, y = base, n, n, x
			if p.first == nil {
				for lane := range 4 {
					pivots[lane] += int32(b[4*y+lane])
				}
				colexWrite(w, p.words+level, pivots)
			}
			continue
		}
		for j := range n {
			q := colexRead(w, src+j)
			for lane := range 4 {
				q[lane] += int32(b[4*x+lane]) - int32(b[4*y+lane])
			}
			colexWrite(w, dst, q)
			dst++
		}
	}
	for j, code := range p.reverse {
		v := colexRead(w, p.words+int(code&7))
		for lane := range 4 {
			v[lane] = -v[lane]
		}
		for x := range int(code >> 3) {
			for lane := range 4 {
				v[lane] += int32(b[4*x+lane])
			}
		}
		colexWrite(w, p.words+8+j, v)
	}
}
