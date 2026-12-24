package blockdot

import (
	"math"
	"math/bits"

	"fmatrix/colpair"
	"fmatrix/rowspan"
)

// A single temporary support mask suffices for all row segments. A
// second pass over its runs is possible without rereading the matrix.
type slotMask [sliceSlots / 32]uint32

func (a *slotMask) fill(row []int8, pairs []colpair.Pair) (width, step int) {
	if len(pairs) != 0 {
		clear(a[:(len(pairs)+31)/32])
		for j, p := range pairs {
			if pairWeight(row, p) != 0 {
				a[j/32] |= 1 << uint(j&31)
			}
		}
		return len(pairs), 1
	}
	width = naturalSlots(len(row))
	naturalMask(a[:(width+31)/32], row)
	return width, 2
}

func scalarMask(dst []uint32, row []int8) {
	clear(dst)
	for i := 0; i < len(row); i += 4 {
		b := uint32(0)
		if row[i] != 0 || i+2 < len(row) && row[i+2] != 0 {
			b = 1
		}
		if i+1 < len(row) && row[i+1] != 0 || i+3 < len(row) && row[i+3] != 0 {
			b |= 2
		}
		dst[i/64] |= b << uint((i/2)&31)
	}
}

// Find a transition to the opposite bit, skipping whole words.
func (a *slotMask) next(x, width int, previous uint32) int {
	for x < width {
		u := (a[x/32] ^ previous) & (^uint32(0) << uint(x&31))
		if u != 0 {
			return min(width, x&^31+bits.TrailingZeros32(u))
		}
		x = x&^31 + 32
	}
	return width
}

func (a *slotMask) choose(width, step int, obj rowspan.Objective, two bool) rowspan.Double {
	var buf [32]rowspan.Run
	runs := buf[:0]
	x := a.next(0, width, 0)
	for x < width && len(runs) < len(buf) {
		end := a.next(x, width, ^uint32(0))
		runs = append(runs, rowspan.Run{Start: x, End: end})
		x = a.next(end, width, 0)
	}
	if !two {
		var q rowspan.Choice
		var ok bool
		if x == width {
			q, ok = rowspan.SeparatedOne(width, step, runs, obj)
		}
		if !ok {
			var err error
			q, err = rowspan.SelectOneMask(width, step, a[:(width+31)/32], obj)
			if err != nil {
				panic("blockdot: invalid support mask")
			}
		}
		return rowspan.Double{Start: q.Start, Length: q.Length, Exceptions: q.Exceptions, Payload: q.Payload, Cost: q.Cost}
	}
	if x == width {
		if q, ok := rowspan.Separated(width, step, runs, obj); ok {
			return q
		}
	}
	q, err := rowspan.SelectMask(width, step, a[:(width+31)/32], obj)
	if err != nil {
		panic("blockdot: invalid support mask")
	}
	return q
}

func (a *Patch4) segment(row []int8, h int) ([]int8, []colpair.Pair) {
	base := h * sliceSlots
	if len(a.pairs) != 0 {
		return row, a.pairs[base:min(base+sliceSlots, a.slots)]
	}
	return row[2*base : min(2*(base+sliceSlots), len(row))], nil
}

// PackTwo4 permits a second dense interval without changing the table,
// sparse word format or the descriptors for zero and one interval.
func PackTwo4(src []int8, m, k int, refine, space bool) (*Patch4, error) {
	return packRanges4(src, m, k, refine, space, true)
}

func packRanges4(src []int8, m, k int, refine, space, two bool) (*Patch4, error) {
	if !validShared(src, m, k) || !panelShape(m, k) || m > (math.MaxInt/4-k-1)/(k+32) {
		return nil, ErrShape
	}
	a := &Patch4{Slice4: Slice4{m: m, k: k, slots: naturalSlots(k)}}
	if refine {
		p, err := colpair.Dense(src, m, k, colpair.Refine)
		if err != nil {
			return nil, ErrShape
		}
		a.pairs = p.Pairs
		a.slots = len(p.Pairs)
	}
	obj := rowspan.Loops
	if space {
		obj = rowspan.Bytes
	}
	a.stride = (a.slots + 7) &^ 7
	g := (a.slots + sliceSlots - 1) / sliceSlots
	a.desc = make([]uint32, m*g)
	var second []uint32
	if two {
		second = make([]uint32, len(a.desc))
	}
	sparse, dense, extra := 0, 0, 0
	var mask slotMask
	for i := range m {
		row := src[i*k : (i+1)*k]
		for h := range g {
			part, pairs := a.segment(row, h)
			width, step := mask.fill(part, pairs)
			q := mask.choose(width, step, obj, two)
			sparse += q.Exceptions
			dense += 2 * (q.Length + q.Length2)
			d := uint32(q.Exceptions)
			if q.Length != 0 {
				d = denseFlag | uint32(q.Start)<<16 | uint32(q.Length)
				if q.Exceptions != 0 {
					d |= mixedFlag
					extra++
				}
				if q.Length2 != 0 {
					d--
					gap := q.Second - q.Start - q.Length
					second[i*g+h] = uint32(gap)<<panelPairShift | uint32(q.Length2)
					extra++
				}
			}
			a.desc[i*g+h] = d
		}
	}
	if sparse+dense == 0 {
		a.stride = 0
		return a, nil
	}
	a.sparse = make([]uint32, sparse)
	a.dense = make([]int8, dense)
	a.outside = make([]uint32, extra)
	a.writeTwo(src, second, g)
	return a, nil
}

// emitOutside writes one of the (at most three) gaps into the single
// ordered exception stream. All local cuts are even, so slicing does
// not change the pairing of bytes 0,2 and 1,3.
func emitOutside(dst []uint32, row []int8, pairs []colpair.Pair, start, end int) int {
	if start >= end {
		return 0
	}
	if len(pairs) > 0 {
		if start == 0 {
			return emitShared(dst, row, pairs[:end], panelPairShift)
		}
		return scalarShared(dst, row, pairs[start:end], start, panelPairShift)
	}
	n := naturalEmit(dst, row[2*start:min(len(row), 2*end)])
	if start != 0 {
		for j := range n {
			dst[j] += uint32(start) << panelPairShift
		}
	}
	return n
}

func (a *Patch4) writeTwo(src []int8, second []uint32, g int) {
	s, w, t := 0, 0, 0
	for i := range a.m {
		row := src[i*a.k : (i+1)*a.k]
		for h, d := range a.desc[i*g : (i+1)*g] {
			if d == 0 {
				continue
			}
			part, pairs := a.segment(row, h)
			width := len(pairs)
			if width == 0 {
				width = naturalSlots(len(part))
			}
			if d&denseFlag == 0 {
				n := emitOutside(a.sparse[s:s+int(d)], part, pairs, 0, width)
				if n != int(d) {
					panic("blockdot: wrong sparse count")
				}
				s += n
				continue
			}
			prev, before := 0, s
			first := int((d & positionMask) >> 16)
			length := int(uint16(d)) + int(d&1)
			var next uint32
			if d&1 != 0 {
				next = second[i*g+h]
			}
			for {
				end := first + length
				dst := a.dense[w : w+2*length]
				if len(pairs) != 0 {
					scatterDense(dst, part, pairs[first:min(width, end)])
				} else {
					copy(dst, part[2*first:min(len(part), 2*end)])
				}
				w += 2 * length
				if d&mixedFlag != 0 {
					s += emitOutside(a.sparse[s:], part, pairs, prev, first)
				}
				prev = end
				if next == 0 {
					break
				}
				first, length = end+int(next>>panelPairShift), int(uint16(next))
				next = 0
			}
			if d&mixedFlag != 0 {
				s += emitOutside(a.sparse[s:], part, pairs, prev, width)
				a.outside[t] = uint32(s - before)
				t++
			}
			if d&1 != 0 {
				a.outside[t] = second[i*g+h]
				t++
			}
		}
	}
	if s != len(a.sparse) || w != len(a.dense) || t != len(a.outside) {
		panic("blockdot: inconsistent two-range counts")
	}
}
