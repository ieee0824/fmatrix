package blockdot

import (
	"math"

	"fmatrix/colpair"
	"fmatrix/rowspan"
)

// Patch4 allows the same row segment to contain one dense range
// and a list of position-bearing records outside it. Only those
// segments pay for one additional count.
type Patch4 struct {
	Slice4
	outside []uint32
}

const mixedFlag uint32 = 1 << 30
const positionMask uint32 = (sliceSlots - 1) << 16

func (p *Patch4) Bytes() int         { return p.Slice4.Bytes() + 4*len(p.outside) }
func (p *Patch4) MixedSegments() int { return len(p.outside) }

// For natural order a partial last group of four input bytes may touch
// both pair slots, even if there are only two input bytes.
func naturalSlots(k int) int { return 2 * ((k + 3) / 4) }

func addOccupied(s *rowspan.Scan, start, end int) {
	if end == start+1 {
		_ = s.Add(start)
	} else {
		_ = s.AddRun(start, end)
	}
}

func selectSpan(s *rowspan.Scan, row []int8, pairs []colpair.Pair, objective rowspan.Objective) rowspan.Choice {
	start := -1
	if len(pairs) > 0 {
		_ = s.Start(len(pairs), 1, objective)
		for j, t := range pairs {
			if pairWeight(row, t) != 0 {
				if start < 0 {
					start = j
				}
			} else if start >= 0 {
				addOccupied(s, start, j)
				start = -1
			}
		}
		if start >= 0 {
			addOccupied(s, start, len(pairs))
		}
	} else {
		slots := naturalSlots(len(row))
		_ = s.Start(slots, 2, objective)
		for j := 0; j < len(row); j += 4 {
			if row[j] != 0 || j+2 < len(row) && row[j+2] != 0 {
				if start < 0 {
					start = j / 2
				}
			} else if start >= 0 {
				addOccupied(s, start, j/2)
				start = -1
			}
			if j+1 < len(row) && row[j+1] != 0 || j+3 < len(row) && row[j+3] != 0 {
				if start < 0 {
					start = j/2 + 1
				}
			} else if start >= 0 {
				addOccupied(s, start, j/2+1)
				start = -1
			}
		}
		if start >= 0 {
			addOccupied(s, start, slots)
		}
	}
	q, err := s.Finish()
	if err != nil {
		panic("blockdot: invalid slot sequence")
	}
	return q
}

// PackPatch4 selects the interval from the left operand alone. A single
// bounded scan state is reused across all rows and segments.
func PackPatch4(src []int8, m, k int, refine, space bool) (*Patch4, error) {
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
		a.slots = len(a.pairs)
	}
	obj := rowspan.Loops
	if space {
		obj = rowspan.Bytes
	}
	a.stride = (a.slots + 7) &^ 7
	g := (a.slots + sliceSlots - 1) / sliceSlots
	a.desc = make([]uint32, m*g)
	sparse, dense, mixed := 0, 0, 0
	var scan rowspan.Scan
	for i := range m {
		row := src[i*k : (i+1)*k]
		for h := range g {
			off := h * sliceSlots
			var q rowspan.Choice
			if refine {
				q = selectSpan(&scan, row, a.pairs[off:min(a.slots, off+sliceSlots)], obj)
			} else {
				q = selectSpan(&scan, row[2*off:min(k, 2*(off+sliceSlots))], nil, obj)
			}
			sparse += q.Exceptions
			dense += 2 * q.Length
			d := uint32(q.Exceptions)
			if q.Length != 0 {
				d = denseFlag | uint32(q.Start)<<16 | uint32(q.Length)
				if q.Exceptions != 0 {
					d |= mixedFlag
					mixed++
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
	a.outside = make([]uint32, mixed)
	s, w, t := 0, 0, 0
	for i := range m {
		row := src[i*k : (i+1)*k]
		for h, d := range a.desc[i*g : (i+1)*g] {
			if d == 0 {
				continue
			}
			base := h * sliceSlots
			var part []int8
			var pairs []colpair.Pair
			if refine {
				pairs = a.pairs[base:min(a.slots, base+sliceSlots)]
			} else {
				part = row[2*base : min(k, 2*(base+sliceSlots))]
			}
			n := int(uint16(d))
			if d&denseFlag == 0 {
				var r int
				if refine {
					r = emitShared(a.sparse[s:s+n], row, pairs, panelPairShift)
				} else {
					r = naturalEmit(a.sparse[s:s+n], part)
				}
				if r != n {
					panic("blockdot: wrong exception count")
				}
				s += n
				continue
			}
			first := int((d & positionMask) >> 16)
			end := first + n
			if refine {
				scatterDense(a.dense[w:w+2*n], row, pairs[first:min(end, len(pairs))])
			} else {
				copy(a.dense[w:w+2*n], part[2*first:min(2*end, len(part))])
			}
			w += 2 * n
			if d&mixedFlag == 0 {
				continue
			}
			before := s
			if refine {
				s += emitShared(a.sparse[s:], row, pairs[:first], panelPairShift)
				if end < len(pairs) {
					s += scalarShared(a.sparse[s:], row, pairs[end:], end, panelPairShift)
				}
			} else {
				s += naturalEmit(a.sparse[s:], part[:2*first])
				if 2*end < len(part) {
					r := naturalEmit(a.sparse[s:], part[2*end:])
					for j := range r {
						a.sparse[s+j] += uint32(end) << panelPairShift
					}
					s += r
				}
			}
			a.outside[t] = uint32(s - before)
			t++
		}
	}
	if s != sparse || w != dense || t != mixed {
		panic("blockdot: inconsistent mixed count")
	}
	return a, nil
}

func (a *Patch4) Mul4(dst []int32, buf []uint32) error {
	if a == nil || a.m == 0 || len(dst) != 4*a.m || len(buf) < a.WorkLen4() {
		return ErrShape
	}
	if a.stride != 0 && len(a.desc) == a.m && a.stream(dst, buf, a.outside) {
		return nil
	}
	if len(a.outside) == 0 {
		return a.Slice4.Mul4(dst, buf)
	}
	if len(a.desc) == a.m {
		a.single(dst, buf)
		return nil
	}
	s, w, t := 0, 0, 0
	g := len(a.desc) / a.m
	for i := range a.m {
		var sums lanes
		for h, d := range a.desc[i*g : (i+1)*g] {
			if d == 0 {
				continue
			}
			panel := buf[h*segmentWords:]
			n := int(uint16(d))
			var v lanes
			if d&denseFlag == 0 {
				v = offsetPanel(a.sparse[s:s+n], panel, false)
				s += n
			} else {
				first := int((d & positionMask) >> 16)
				row := a.dense[w : w+2*n]
				if d&mixedFlag == 0 {
					v = densePanel(row, panel[4*first:])
				} else {
					r := int(a.outside[t])
					v = patchPanel(row, a.sparse[s:s+r], panel, first)
					t++
					s += r
				}
				w += 2 * n
			}
			sums.add(v)
		}
		sums.put(dst, i)
	}
	return nil
}

// A single right segment needs no per-row partial sums. In particular
// a mixed row calls patchPanel just once, storing only its final result.
func (a *Patch4) single(dst []int32, buf []uint32) {
	s, w, t := 0, 0, 0
	for i, d := range a.desc {
		n := int(uint16(d))
		if d&denseFlag == 0 {
			offsetPanel(a.sparse[s:s+n], buf, false).put(dst, i)
			s += n
			continue
		}
		first := int((d & positionMask) >> 16)
		row := a.dense[w : w+2*n]
		if d&mixedFlag == 0 {
			densePanel(row, buf[4*first:]).put(dst, i)
		} else {
			r := int(a.outside[t])
			patchPanel(row, a.sparse[s:s+r], buf, first).put(dst, i)
			t++
			s += r
		}
		w += 2 * n
	}
}

func scalarPatchPanel(row []int8, items, buf []uint32, first int) lanes {
	out := scalarDensePanel(row, buf[4*first:])
	out.add(scalarOffsetPanel(items, buf, false))
	return out
}
