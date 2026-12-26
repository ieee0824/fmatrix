//go:build !armprobe || fourprobe

package indexpanel

import "math"

// CircleFour stores the same eight ranks as Circle with a byte for
// each low digit and two bytes jointly addressing two high quartets.
type CircleFour struct {
	low     []uint64
	tag     []uint16
	high    []uint32
	wide    []uint64
	overlap bool
}

// There are 2157 nondecreasing quadruples with sum <= 28. The lookup
// used only at conversion reserves zero for a missing quadruple.
type quartetEncoder struct {
	offset [8 * 10 * 15]uint16
	lookup [2157]uint16
	order  [35][8]byte
}

func (e *quartetEncoder) init() {
	next := 0
	for a := 0; a*4 <= 28; a++ {
		for b := a; a+3*b <= 28; b++ {
			for c := b; a+b+2*c <= 28; c++ {
				e.offset[a*150+b*15+c] = uint16(next - c)
				next += 29 - a - b - 2*c
			}
		}
	}
	if next != len(e.lookup) {
		panic("quartet inventory")
	}
	for i, w := range circleQuartets {
		a, b, c, d := w&255, w>>8&255, w>>16&255, w>>24
		e.lookup[uint32(e.offset[150*a+15*b+c])+d] = uint16(i + 1)
	}
	// The first group contains the smallest digit. Try its three
	// companions in reverse order, including the largest gap early.
	k := 0
	for z := 7; z >= 3; z-- {
		for y := z - 1; y >= 2; y-- {
			for x := y - 1; x >= 1; x-- {
				r := &e.order[k]
				r[1], r[2], r[3] = byte(x), byte(y), byte(z)
				at := 4
				for j := 1; j < 8; j++ {
					if j != x && j != y && j != z {
						r[at] = byte(j)
						at++
					}
				}
				k++
			}
		}
	}
}

func (e *quartetEncoder) code(a, b, c, d uint32) int {
	j := 150*(a>>8) + 15*(b>>8) + (c >> 8)
	return int(e.lookup[uint32(e.offset[j])+(d>>8)]) - 1
}

// Assign AA, AB, BB and CA to disjoint 128-by-128 rectangles.
// For the second layout the overlapping bit is the top bit of
// the first address and the low bit of the second address.
func quartetTag(u, v int, overlap bool) uint16 {
	if !overlap {
		if u >= 256 {
			u -= 128
		}
		return uint16(u | v<<8)
	}
	if v < 128 {
		if u >= 256 {
			u -= 128
		}
		return uint16(u | (2*v+1)<<8)
	}
	if u >= 128 {
		u = 2 * (u - 128)
	} else {
		u = 2*u + 1
	}
	return uint16(u | ((v-128)*2)<<8)
}

func (e *quartetEncoder) encode(a [8]uint32, overlap bool) (uint64, uint16) {
	for i := 1; i < 8; i++ {
		v, j := a[i], i
		for j > 0 && a[j-1] > v {
			a[j] = a[j-1]
			j--
		}
		a[j] = v
	}
	for _, r := range e.order {
		u := e.code(a[r[0]], a[r[1]], a[r[2]], a[r[3]])
		if u < 0 {
			continue
		}
		v := e.code(a[r[4]], a[r[5]], a[r[6]], a[r[7]])
		if v < 0 {
			continue
		}
		// If a C quartet is used, the other must be A. Otherwise
		// put any B quartet second.
		s := 0
		if v >= 256 || (u >= 128 && u < 256 && v < 128) {
			u, v = v, u
			s = 4
		}
		var low uint64
		for j := range 4 {
			x, y := a[r[s+j]]&255, a[r[4-s+j]]&255
			low |= uint64(x|y<<8) << (16 * j)
		}
		return low, quartetTag(u, v, overlap)
	}
	panic("quartet cover incomplete")
}

func (p *CircleFour) dictionary(expanded bool) {
	n := len(circleQuartets)
	if p.overlap {
		n += 128
	}
	if expanded {
		p.wide = make([]uint64, n)
	} else if p.overlap {
		p.high = make([]uint32, n)
	} else {
		p.high = circleQuartets[:]
		return
	}
	for i := range n {
		j := i
		if p.overlap {
			switch {
			case i < 256:
				j = i/2 + 128*(1-i%2)
			case i < 384:
				j = i - 256
			default:
				j = i - 128
			}
		}
		w := circleQuartets[j]
		if expanded {
			for k := range 4 {
				p.wide[i] |= uint64(w>>(8*k)&255) << (16*k + 8)
			}
		} else {
			p.high[i] = w
		}
	}
}

// PackCircleFour toggles the shared address bit and, separately,
// pre-expanding the quartet table from 4 to 8 bytes per entry.
func PackCircleFour(cols []byte, m, k, d int, overlap, expanded bool) (*CircleFour, error) {
	if k != 128 || d != 16 || m < 1 || m > math.MaxInt/32 || len(cols) != 16*m || !validColumns(cols, m, k, d) {
		return nil, ErrShape
	}
	p := &CircleFour{low: make([]uint64, m), tag: make([]uint16, m), overlap: overlap}
	p.dictionary(expanded)
	var encoder quartetEncoder
	encoder.init()
	for i := range m {
		row := (*[16]byte)(cols[16*i : 16*i+16])
		start := circlePhase(row)
		var ids [8]uint32
		for j := range 8 {
			at := start + 2*j
			x, y := int(row[at]), int(row[(at+1)&15])
			ids[j] = circleRank(x, (y-x)&127)
		}
		p.low[i], p.tag[i] = encoder.encode(ids, overlap)
	}
	return p, nil
}

func (p *CircleFour) Bytes() int    { return 10*len(p.low) + 4*len(p.high) + 8*len(p.wide) }
func (p *CircleFour) WorkLen4() int { return 2 * circleEntries }

func (p *CircleFour) ids(i int) (out [8]uint32) {
	tag := p.tag[i]
	u, v := tag&255, tag>>8
	if p.overlap {
		u = tag & 511
	} else {
		u += u &^ v & 128
	}
	for k, x := range [2]uint16{u, v} {
		for j := range 4 {
			lo := uint32(p.low[i]>>(16*j+8*k)) & 255
			if len(p.high) > 0 {
				out[j*2+k] = lo | (p.high[x]>>(8*j)&255)<<8
			} else {
				out[j*2+k] = lo | uint32(p.wide[x]>>(16*j)&0xff00)
			}
		}
	}
	return
}

func (p *CircleFour) Mul4(dst []int32, b []int8, work []uint32) error {
	if p == nil || len(p.low) == 0 || len(dst) != 4*len(p.low) || len(b) != 512 || len(work) < p.WorkLen4() {
		return ErrShape
	}
	native := quotaNative(b, work) && (quartetVariants || (!p.overlap && len(p.high) > 0))
	fillCircle(work, b, native)
	if native {
		var small *uint32
		var large *uint64
		if len(p.high) > 0 {
			small = &p.high[0]
		} else {
			large = &p.wide[0]
		}
		layout := 0
		if p.overlap {
			layout = 1
		}
		circleFourRows(&dst[0], &p.low[0], &p.tag[0], small, large, &work[0], len(p.low), layout)
	} else {
		for i := range p.low {
			var sum [4]int32
			for _, rank := range p.ids(i) {
				for j := range 4 {
					sum[j] += int32(int16(work[2*int(rank)+j/2] >> (16 * (j & 1))))
				}
			}
			copy(dst, sum[:])
			dst = dst[4:]
		}
	}
	return nil
}
