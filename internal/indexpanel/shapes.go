//go:build !armprobe || shapeprobe

package indexpanel

import "math/bits"

// Shapes groups width-four intervals by the mask of starts that are
// actually used. The first start is always present. The remaining
// three bits select a specialized loop, not a field in each descriptor.
type Shapes struct {
	words  []uint32
	starts []uint16
	counts []uint16
	slots  int
	last   bool
}

func PackShapes(cols []byte, m, k, d int) (*Shapes, error) {
	p, err := fragmentSource(cols, m, k, d)
	if err != nil {
		return nil, err
	}
	return shapePlan(p), nil
}

// Only the first field of a row is limited to 11 bits. Six others
// need 12 bits. The long field is the only one that can reach d=57.
func shapeRegion(ds, regions int) int {
	if regions == 1 || ds <= 16 {
		return 0
	}
	if regions == 2 || ds <= 32 {
		return 8
	}
	return 16
}

func shapePlan(p *Bands) *Shapes {
	f := &Shapes{words: p.words, last: p.ds[len(p.ds)-1] == 57}
	bands := len(p.ds)
	if f.last {
		bands--
	}
	end := uint32(128 * bands)
	var marks [128 * 56]uint16
	for i := 0; i < len(f.words); i += 3 {
		for _, id := range adjacentIDs(f.words[i:]) {
			if id < end {
				f.slots += 1 - int(marks[id])
				marks[id] = 1
			}
		}
	}
	regions := 1
	if f.slots > 2048 {
		regions = 2
	}
	if f.slots > 4096 {
		regions = 3
	}
	f.counts = make([]uint16, 8*regions)
	// Replace each occupied anchor with an odd 4-bit mask. Positions
	// in its span will be skipped on both this pass and the next.
	total := 0
	for j := range bands {
		bin := shapeRegion(int(p.ds[j]), regions)
		line := marks[128*j : 128*(j+1)]
		for x := 0; x < 128; {
			if line[x] == 0 {
				x++
				continue
			}
			mask := uint16(1)
			for t := 1; t < 4 && x+t < 128; t++ {
				mask |= line[x+t] << t
			}
			line[x] = mask
			f.counts[bin+int(mask>>1)]++
			total++
			x += 4
		}
	}
	f.starts = make([]uint16, total)
	var di, ri [24]uint16
	var desc, rank uint16
	for bin, n := range f.counts {
		di[bin], ri[bin] = desc, rank
		desc += n
		rank += n * uint16(1+bits.OnesCount8(uint8(bin&7)))
	}
	for j := range bands {
		d := int(p.ds[j])
		region := shapeRegion(d, regions)
		line := marks[128*j : 128*(j+1)]
		for x := 0; x < 128; {
			mask := line[x]
			if mask == 0 {
				x++
				continue
			}
			bin := region + int(mask>>1)
			f.starts[di[bin]] = uint16(x | ((x+d)&127)<<8)
			di[bin]++
			for v := mask; v != 0; v &= v - 1 {
				line[x+bits.TrailingZeros16(v)] = ri[bin]
				ri[bin]++
			}
			x += 4
		}
	}
	for i := 0; i < len(f.words); i += 3 {
		ids := adjacentIDs(f.words[i:])
		for j, v := range ids {
			if v < end {
				ids[j] = uint32(marks[v])
			} else {
				ids[j] = uint32(rank) + (v - end)
			}
		}
		a := ids[0] | ids[1]<<11
		b := ids[2] | ids[3]<<12
		c := ids[4] | ids[5]<<12
		d := ids[6] | ids[7]<<12
		f.words[i], f.words[i+1], f.words[i+2] = a|b<<24, b>>8|c<<16, c>>16|d<<8
	}
	return f
}

func (f *Shapes) Bytes() int {
	return 4*len(f.words) + 2*(len(f.starts)+len(f.counts)) + 1
}

func (f *Shapes) WorkLen4() int {
	n := f.slots
	if f.last {
		n += 64
	}
	return 2 * n
}

func (f *Shapes) fill(w []uint32, b []int8, native bool) {
	if native {
		var ext circleRight
		copy(ext.b[:], b)
		// A regular anchor is reduced modulo 128 before any vector load.
		tail := 3
		if f.last {
			tail = 57
		}
		copy(ext.b[512:], b[:tail*4])
		shapeFill(&w[0], &ext.b[0], &f.starts[0], &f.counts[0], len(f.counts)/8, f.last)
		return
	}
	pos, which := 0, 0
	emit := func(x, y int) {
		for k := 0; k < 4; k += 2 {
			u, v := 4*(x&127)+k, 4*(y&127)+k
			lo := int16(b[u]) + int16(b[v])
			hi := int16(b[u+1]) + int16(b[v+1])
			w[pos] = uint32(uint16(lo)) | uint32(hi)<<16
			pos++
		}
	}
	for bin, n := range f.counts {
		for range n {
			a := f.starts[which]
			which++
			mask := 1 | (bin&7)<<1
			for mask != 0 {
				i := bits.TrailingZeros(uint(mask))
				emit(int(a&255)+i, int(a>>8)+i)
				mask &= mask - 1
			}
		}
	}
	if f.last {
		for x := 0; x < 128; x += 2 {
			emit(x, x+57)
		}
	}
}

func (f *Shapes) Mul4(dst []int32, b []int8, work []uint32) error {
	if f == nil || len(f.words) == 0 || len(dst) != 4*(len(f.words)/3) || len(b) != 512 || len(work) < f.WorkLen4() {
		return ErrShape
	}
	native := quotaNative(b, work)
	f.fill(work, b, native)
	if native {
		adjacentRows(&dst[0], &f.words[0], &work[0], len(f.words)/3, 1)
		return nil
	}
	for i := 0; i < len(f.words); i += 3 {
		var sum [4]int32
		for _, r := range adjacentIDs(f.words[i:]) {
			for j := range 4 {
				sum[j] += int32(int16(work[2*int(r)+j/2] >> (16 * (j & 1))))
			}
		}
		copy(dst, sum[:])
		dst = dst[4:]
	}
	return nil
}
