package blockdot

import (
	"math"

	"fmatrix/colpair"
	"fmatrix/rowspan"
)

// PackChain4 stores arbitrarily many ranges in a table segment. The first
// word and each extension use the same continuation rule: subtract one
// from the length if another range follows. No lookahead in the product.
func PackChain4(src []int8, m, k int, refine, space bool) (*Patch4, error) {
	return packChain4(src, m, k, refine, space, nil)
}

// A non-nil order requests cell voting with natural cuts. Tally while
// the support mask is hot, before allocating either coefficient stream.
func packChain4(src []int8, m, k int, refine, space bool, order *cellOrder) (*Patch4, error) {
	a, err := allocateChain4(src, m, k, refine, space, order, nil)
	if err != nil || a.stride == 0 {
		return a, err
	}
	g := len(a.desc) / m
	if order != nil && len(order.codes) != 0 {
		order.emitChain(a, src, g)
	} else {
		a.writeChain(src, g)
	}
	return a, nil
}

// A special encoding may change the count word and consume fewer
// sparse words. This hook is only requested for experimental formats.
type sparseEncoding struct {
	mode          int
	saved, groups int
	credit        int
	quota         [2]int
}

// Keep the allocation step independent of emission.
// Ordinary chains and cell pairing use the same cut and allocation rules.
func allocateChain4(src []int8, m, k int, refine, space bool, order *cellOrder, encoding *sparseEncoding) (*Patch4, error) {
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
	var solver rowspan.ChainSolver
	var hist cellVotes
	var mask slotMask
	var scratch [64]uint32
	extra := scratch[:0]
	sparse, dense := 0, 0
	for i := range m {
		row := src[i*k : (i+1)*k]
		for h := range g {
			part, pairs := a.segment(row, h)
			width, step := mask.fill(part, pairs)
			q, err := solver.Select(width, step, mask[:(width+31)/32], obj)
			if err != nil {
				panic("blockdot: invalid mask")
			}
			sparse += q.Exceptions
			count := uint32(q.Exceptions)
			if encoding != nil && q.Exceptions > 0 {
				tag, saved, groups := encoding.measure(&mask, q.Ranges, width, q.Exceptions)
				count = tag
				encoding.saved += saved
				encoding.groups += groups
			}
			if order != nil && q.Exceptions != 0 {
				if hist == nil {
					hist = make(cellVotes, (k+3)/4)
				}
				hist[h*(sliceSlots/2):].tally(part, &mask, q.Ranges, width)
			}
			d := count
			if len(q.Ranges) > 0 {
				d = denseFlag
				if q.Exceptions != 0 {
					d |= mixedFlag
					extra = append(extra, count)
				}
				prev := 0
				for j, w := range q.Ranges {
					length := uint32(w.End - w.Start)
					dense += 2 * int(length)
					if j+1 < len(q.Ranges) {
						length--
					}
					if j == 0 {
						d |= uint32(w.Start)<<16 | length
					} else {
						extra = append(extra, uint32(w.Start-prev)<<panelPairShift|length)
					}
					prev = w.End
				}
			}
			a.desc[i*g+h] = d
		}
	}
	if sparse+dense == 0 {
		a.stride = 0
		return a, nil
	}
	// Keep only exact-length arrays in the plan. The growing extension
	// stream is temporary and is charged to preparation in the probe.
	a.outside = make([]uint32, len(extra))
	copy(a.outside, extra)
	if hist != nil && sparse > 1 {
		var saved int
		*order, saved = hist.choose()
		sparse -= saved
	}
	if encoding != nil {
		encoding.finish()
		sparse -= encoding.saved
	}
	a.sparse = make([]uint32, sparse)
	a.dense = make([]int8, dense)
	return a, nil
}

func (a *Patch4) writeChain(src []int8, g int) {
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
					panic("blockdot: chain sparse count")
				}
				s += n
				continue
			}
			before, cnt := s, 0
			if d&mixedFlag != 0 {
				cnt = int(a.outside[t])
				t++
			}
			prev, first := 0, int((d&positionMask)>>16)
			for {
				if cnt != 0 {
					s += emitOutside(a.sparse[s:], part, pairs, prev, first)
				}
				n := int(uint16(d)) + int(d&1)
				end := first + n
				dst := a.dense[w : w+2*n]
				if len(pairs) > 0 {
					scatterDense(dst, part, pairs[first:min(end, width)])
				} else {
					copy(dst, part[2*first:min(2*end, len(part))])
				}
				prev = end
				w += 2 * n
				if d&1 == 0 {
					break
				}
				d = a.outside[t]
				t++
				first = prev + int(d>>panelPairShift)
			}
			if cnt != 0 {
				s += emitOutside(a.sparse[s:], part, pairs, prev, width)
			}
			if s-before != cnt {
				panic("blockdot: chain exception count")
			}
		}
	}
	if s != len(a.sparse) || w != len(a.dense) || t != len(a.outside) {
		panic("blockdot: inconsistent chain counts")
	}
}
