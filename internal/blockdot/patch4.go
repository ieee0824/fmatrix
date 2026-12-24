package blockdot

import (
	"fmatrix/colpair"
	"fmatrix/rowspan"
)

// Patch4 stores dense ranges and a list of position-bearing records
// outside them. The extra words for a segment, in order, are a count
// if mixed and a gap/length pair per additional dense range.
type Patch4 struct {
	Slice4
	outside []uint32
}

const mixedFlag uint32 = 1 << 30
const positionMask uint32 = (sliceSlots - 1) << 16

func (p *Patch4) Bytes() int { return p.Slice4.Bytes() + 4*len(p.outside) }

func (p *Patch4) SecondSegments() int {
	count := 0
	for _, d := range p.desc {
		if d&denseFlag != 0 {
			count += int(d & 1)
		}
	}
	return count
}

func (p *Patch4) MixedSegments() int {
	count := 0
	for _, d := range p.desc {
		if d&mixedFlag != 0 {
			count++
		}
	}
	return count
}

// ExtraRanges includes the second and all subsequent intervals.
func (p *Patch4) ExtraRanges() int { return len(p.outside) - p.MixedSegments() }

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

// PackPatch4 permits up to one dense interval per row segment.
// It shares preparation and endpoint filters with PackTwo4.
func PackPatch4(src []int8, m, k int, refine, space bool) (*Patch4, error) {
	return packRanges4(src, m, k, refine, space, false)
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
				n += n & 1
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
				for d&1 != 0 {
					d = a.outside[t]
					t++
					first += n + int(d>>panelPairShift)
					n = int(uint16(d)) + int(d&1)
					v.add(densePanel(a.dense[w:w+2*n], panel[4*first:]))
					w += 2 * n
				}
			}
			sums.add(v)
		}
		sums.put(dst, i)
	}
	return nil
}

func scalarPatchPanel(row []int8, items, buf []uint32, first int) lanes {
	out := scalarDensePanel(row, buf[4*first:])
	out.add(scalarOffsetPanel(items, buf, false))
	return out
}
