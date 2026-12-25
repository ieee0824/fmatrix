package blockdot

// cellOrder stores one matching for every 1, 4, or 65536 cells. Even the
// widest supported matrix has fewer than 65536 four-column cells.
type cellOrder struct {
	shift uint
	codes []byte
}

// A sparse cell is represented here as bytes [a,c,b,d], in the order
// of its two records. Exactly two nonzeros vote for one of the 3 pairings.
func cellVote(x uint32) int {
	// Per byte, the low seven bits plus 127 are at most 254, so
	// there is no carry between lanes. The high bit of that sum
	// detects a nonzero low part. OR in the original sign bits.
	const low = 0x7f7f7f7f
	mask := (x | ((x & low) + low)) & 0x80808080
	switch mask {
	case 0x00008080, 0x80800000:
		return 0 // ac or bd
	case 0x00800080, 0x80008000:
		return 1 // ab or cd
	case 0x80000080, 0x00808000:
		return 2 // ad or bc
	}
	return -1
}

// Replace (a,c) (b,d) with (a,b) (c,d) or (a,d) (b,c).
func matchCell(x uint32, code byte) uint32 {
	if code == 0 {
		return x
	}
	high := 8 + 8*uint(code)
	d := ((x >> 8) ^ (x >> high)) & 255
	return x ^ (d << 8) ^ (d << high)
}

func (q cellOrder) code(cell int) byte {
	i := cell >> q.shift
	if i >= len(q.codes) { // end padding in a dense range
		return 0
	}
	return q.codes[i]
}

// walkCells visits existing records in cell order. With votes != nil it
// only counts useful pairs. Otherwise it writes exactly the new number
// of records to out, updates counts, and rearranges dense cells in place.
// All decoded ranges start and end on even slots. A nonempty cell stays
// nonempty, so flags and offsets in the extension array are unchanged.
func (q cellOrder) walkCells(p *Patch4, votes [][3]int, out []uint32) {
	in, at, t, w := 0, 0, 0, 0
	segments := len(p.desc) / p.m
	for i, d := range p.desc {
		base := (i % segments) * (sliceSlots / 2)
		var count *uint32
		if d&denseFlag == 0 {
			count = &p.desc[i]
		} else if d&mixedFlag != 0 {
			count = &p.outside[t]
			t++
		}
		if count != nil {
			last, prior := in+int(*count), at
			for in < last {
				item := p.sparse[in]
				in++
				cell := int(item >> (panelPairShift + 1))
				x := (item & 65535) << (16 * ((item >> panelPairShift) & 1))
				if in < last && p.sparse[in]>>(panelPairShift+1) == uint32(cell) {
					x |= p.sparse[in] << 16
					in++
				}
				if votes != nil {
					if v := cellVote(x); v >= 0 {
						votes[(base+cell)>>q.shift][v]++
					}
					continue
				}
				x = matchCell(x, q.code(base+cell))
				for j := range 2 {
					if x&65535 != 0 {
						out[at] = uint32(2*cell+j)<<panelPairShift | x&65535
						at++
					}
					x >>= 16
				}
			}
			if votes == nil {
				*count = uint32(at - prior)
			}
		}
		if d&denseFlag == 0 {
			continue
		}
		first := int((d&positionMask)>>16) / 2
		for {
			n := (int(uint16(d)) + int(d&1)) / 2
			if votes == nil {
				for j := range n {
					code := q.code(base + first + j)
					if code != 0 {
						pos := w + 4*j
						other := pos + 1
						if code == 2 {
							other = pos + 3
						}
						p.dense[pos+2], p.dense[other] = p.dense[other], p.dense[pos+2]
					}
				}
			}
			w += 4 * n
			if d&1 == 0 {
				break
			}
			d = p.outside[t]
			t++
			first += n + int(d>>(panelPairShift+1))
		}
	}
	if in != len(p.sparse) || t != len(p.outside) || w != len(p.dense) || at != len(out) {
		panic("blockdot: inconsistent paired cells")
	}
}

// Count only complete groups. Tails are consumed before advancing
// to the next row segment, regardless of the data layout of p.sparse.
func (p *Patch4) cellGroups() int {
	g, t := 0, 0
	for _, d := range p.desc {
		if d&denseFlag == 0 {
			g += int(d) / 4
			continue
		}
		if d&mixedFlag != 0 {
			g += int(p.outside[t]) / 4
			t++
		}
		for d&1 != 0 {
			d = p.outside[t]
			t++
		}
	}
	return g
}

// chooseCells is a fixed-granularity control for the experiment.
func chooseCells(p *Patch4, shift uint) cellOrder {
	if p == nil || p.m == 0 || len(p.pairs) != 0 || (shift != 0 && shift != 2 && shift != 16) {
		panic("blockdot: invalid cell schedule")
	}
	sets := 1 + ((p.k - 1) >> (shift + 2))
	q := cellOrder{shift, make([]byte, sets)}
	votes := make([][3]int, sets)
	q.walkCells(p, votes, nil)
	saved := 0
	for i, v := range votes {
		best := cellWinner(v)
		q.codes[i] = best
		saved += v[best] - v[0]
	}
	if saved != 0 {
		out := make([]uint32, len(p.sparse)-saved)
		q.walkCells(p, nil, out)
		p.sparse = out
	}
	return q
}
