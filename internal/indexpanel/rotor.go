//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && hopprobe && rotorprobe)

package indexpanel

import "encoding/binary"

type RotorMode byte

const (
	RotorPositive RotorMode = iota
	RotorShared
	RotorBulk
	RotorTen
	RotorTight
)

// RotorPlan uses the same right table as HopPlan. The sign of each
// displacement is a property of the group, never a bit in the code.
type RotorPlan struct {
	m, width, groups, stride int
	mode                     RotorMode
	code                     []byte
}

func (p *RotorPlan) Bytes() int { return len(p.code) }
func (p *RotorPlan) WorkLen4() int {
	full := p.groups - 1
	return 2 * ((full << p.width) + (1 << (128 - full*p.width)))
}

// For two adjacent W-word windows read backwards from their boundary
// for the first, forwards for the second. A left displacement W encodes
// as 0: both window starts are the empty sum. An unpaired final window
// and the two-bit tail of a ten-bit stream can use their own origin.
func (p *RotorPlan) base(g int) (origin, sign, mask int) {
	size := 256
	x := g << p.width
	if p.mode == RotorTen {
		if g*p.width == 126 {
			return x, 1, 3
		}
		size = 1024
	}
	start := x &^ (size - 1)
	if p.mode != RotorPositive && start&size == 0 && start+size < p.WorkLen4()/2 {
		return start + size, -1, size - 1
	}
	return start, 1, size - 1
}

func PackRotor(a []int8, m, width int, mode RotorMode) (*RotorPlan, error) {
	if m <= 0 || m > len(a)/128 || len(a) != 128*m || width < 6 || width > 8 || mode > RotorTight ||
		(width == 8 && mode == RotorTight) {
		return nil, ErrShape
	}
	n := 127/width + 1
	stride := (n + 3) &^ 3
	length := stride * m
	if mode == RotorTen {
		stride = 4 * ((128/width + 2) / 3)
		length = stride * m
	}
	if mode == RotorTight {
		stride = n &^ 3
		length = n * m
	}
	p := &RotorPlan{m, width, n, stride, mode, make([]byte, length)}
	var offset, sign, mask [22]int
	for g := range n {
		origin, d, limit := p.base(g)
		offset[g], sign[g], mask[g] = (g<<width)-origin, d, limit
	}
	for i := range m {
		row := a[i*128 : (i+1)*128]
		code := p.code[i*stride : (i+1)*stride]
		var word uint32
		for g := range n {
			lo := g * width
			x := 0
			for d, v := range row[lo:min(128, lo+width)] {
				if uint8(v) > 1 {
					return nil, ErrShape
				}
				x |= int(v) << d
			}
			selector := ((offset[g] + x) * sign[g]) & mask[g]
			switch {
			case mode == RotorTen:
				if lo == 126 {
					// 21 six-bit or 18 seven-bit masks fill a multiple
					// of three fields. Reuse bits 30 and 31 of the last word.
					code[stride-1] |= byte(selector) << 6
				} else {
					word |= uint32(selector) << (10 * (g % 3))
					if g%3 == 2 || g == n-1 {
						binary.LittleEndian.PutUint32(code[4*(g/3):], word)
						word = 0
					}
				}
			case g >= stride:
				p.code[m*stride+i*(n-stride)+g-stride] = byte(selector)
			default:
				code[g] = byte(selector)
			}
		}
	}
	return p, nil
}

func (p *RotorPlan) position(i, g int) int {
	origin, sign, mask := p.base(g)
	code := p.code[i*p.stride : (i+1)*p.stride]
	var selector int
	switch {
	case p.mode == RotorTen && mask == 3:
		selector = int(code[p.stride-1] >> 6)
	case p.mode == RotorTen:
		val := binary.LittleEndian.Uint32(code[4*(g/3):])
		selector = int((val >> (10 * (g % 3))) & 1023)
	case g >= p.stride:
		selector = int(p.code[p.m*p.stride+i*(p.groups-p.stride)+g-p.stride])
	default:
		selector = int(code[g])
	}
	return origin + sign*selector
}

func (p *RotorPlan) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m == 0 || len(dst) != p.m*4 || len(b) != 512 || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if p.nativeRotor(dst, b, w) {
		return nil
	}
	for g := range p.groups {
		var terms [8]uint64
		l := min(p.width, 128-g*p.width)
		for j := range l {
			terms[j] = codeInput(b, g*p.width+j, false)
		}
		roundBlockGo(w[(2*g)<<p.width:], 0, terms[:l], false)
	}
	for i := range p.m {
		var v uint64
		for g := range p.groups {
			v = roundAdd(v, roundEntry(w, p.position(i, g)), false)
		}
		projectStore(dst[4*i:], v)
	}
	return nil
}
