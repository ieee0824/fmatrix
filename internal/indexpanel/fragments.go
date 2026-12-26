//go:build !armprobe || fragmentprobe

package indexpanel

// Fragments keeps only aligned intervals of starts for the selected
// diagonals. Each interval stores the row offsets of two streams in
// the extended right operand. The row decoder is identical to Circle.
type Fragments struct {
	words  []uint32
	starts []uint16
	width  int
	last   bool
}

func PackFragments(cols []byte, m, k, d, width int) (*Fragments, error) {
	if width != 4 && width != 8 && width != 16 {
		return nil, ErrShape
	}
	p, err := fragmentSource(cols, m, k, d)
	if err != nil {
		return nil, err
	}
	return makeFragments(p, width), nil
}

// Consume a private radius stream. Compressing the table in place
// only decreases each rank. No field changes its width or position.
func makeFragments(p *Bands, width int) *Fragments {
	f := &Fragments{words: p.words, width: width, last: p.ds[len(p.ds)-1] == 57}
	bands := len(p.ds)
	if f.last {
		bands--
	}
	var remap [56 * 32]uint16
	count := 0
	shift := uint(2)
	if width == 8 {
		shift = 3
	} else if width == 16 {
		shift = 4
	}
	end := uint32(128 * bands)
	for i := 0; i < len(f.words); i += 3 {
		for _, v := range adjacentIDs(f.words[i:]) {
			if v < end {
				j := v >> shift
				count += 1 - int(remap[j])
				remap[j] = 1
			}
		}
	}
	f.starts = make([]uint16, 0, count)
	for j := range int(end) >> shift {
		if remap[j] != 0 {
			start := j << shift
			x := start & 127
			y := x + int(p.ds[start>>7])
			remap[j] = uint16(len(f.starts) << shift)
			f.starts = append(f.starts, uint16(x|y<<8))
		}
	}
	mask := uint32(width - 1)
	final := uint32(count << shift)
	for i := 0; i < len(f.words); i += 3 {
		ids := adjacentIDs(f.words[i:])
		for j, v := range ids {
			if v < end {
				ids[j] = uint32(remap[v>>shift]) | (v & mask)
			} else {
				ids[j] = final + (v - end)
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

// Width selects the kernel. The flag indicating a distance-57 suffix
// occupies one more payload byte outside the interval list.
func (p *Fragments) Bytes() int { return 4*len(p.words) + 2*len(p.starts) + 1 }
func (p *Fragments) WorkLen4() int {
	n := 2 * p.width * len(p.starts)
	if p.last {
		n += 128
	}
	return n
}

func (p *Fragments) fill(w []uint32, b []int8, native bool) {
	if native {
		var ext circleRight
		copy(ext.b[:], b)
		copy(ext.b[512:], b[:57*4])
		fragmentFill(&w[0], &ext.b[0], &p.starts[0], len(p.starts), p.width, p.last)
		return
	}
	i := 0
	for at := 0; at <= len(p.starts); at++ {
		var x, y int
		step, n := 1, p.width
		if at == len(p.starts) {
			if !p.last {
				break
			}
			x, y, step, n = 0, 57, 2, 64
		} else {
			x, y = int(p.starts[at]&255), int(p.starts[at]>>8)
		}
		for range n {
			for j := 0; j < 4; j += 2 {
				lo := int16(b[4*x+j]) + int16(b[4*(y&127)+j])
				hi := int16(b[4*x+j+1]) + int16(b[4*(y&127)+j+1])
				w[i] = uint32(uint16(lo)) | uint32(hi)<<16
				i++
			}
			x += step
			y += step
		}
	}
}

func (p *Fragments) Mul4(dst []int32, b []int8, work []uint32) error {
	if p == nil || len(p.words) == 0 || len(dst) != 4*(len(p.words)/3) || len(b) != 512 || len(work) < p.WorkLen4() {
		return ErrShape
	}
	native := quotaNative(b, work)
	p.fill(work, b, native)
	if native {
		adjacentRows(&dst[0], &p.words[0], &work[0], len(p.words)/3, 1)
		return nil
	}
	for i := 0; i < len(p.words); i += 3 {
		var sum [4]int32
		for _, rank := range adjacentIDs(p.words[i:]) {
			for j := range 4 {
				sum[j] += int32(int16(work[2*int(rank)+j/2] >> (16 * (j & 1))))
			}
		}
		copy(dst, sum[:])
		dst = dst[4:]
	}
	return nil
}
