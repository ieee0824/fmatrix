//go:build !armprobe || intervalprobe

package indexpanel

// IntervalMode selects how to partition the starts on each diagonal.
// No interval crosses a diagonal boundary. Lengths range from 1 to 4.
type IntervalMode uint8

const (
	FreeFour        IntervalMode = iota // minimum count, four slots per descriptor
	FewestIntervals                     // minimize count, then retained slots
	FewestSlots                         // no holes, then minimum count
)

// PackIntervals keeps the same 8 pairs as PackFragments(width=4).
// Fixed length can reuse Fragments and all its machine code directly.
// Variable length still writes four sums, then advances by 1..4.
func PackIntervals(cols []byte, m, k, d int, mode IntervalMode) (Product, error) {
	if mode > FewestSlots {
		return nil, ErrShape
	}
	p, err := fragmentSource(cols, m, k, d)
	if err != nil {
		return nil, err
	}
	return intervalPlan(p, mode), nil
}

// A marker is zero for an unused start, one for an occupied start, or
// (1 + length) for the beginning of a selected interval. Marking first
// allows the final descriptor slice to be allocated at its exact size.
func markIntervals(marks []uint16, mode IntervalMode) int {
	count := 0
	if mode == FreeFour {
		// Greedy from the left gives the minimum number. Shift the
		// packed suffix left if a tile would protrude past the end.
		var anchors [32]byte
		for x := 0; x < len(marks); {
			if marks[x] == 0 {
				x++
				continue
			}
			anchors[count] = byte(x)
			count++
			x += 4
		}
		for j, x := range anchors[:count] {
			marks[min(int(x), len(marks)-4*(count-j))] = 5
		}
		return count
	}
	if mode == FewestSlots {
		// Splitting at any hole saves at least eight bytes of work
		// for at most two extra bytes of descriptor.
		for x := 0; x < len(marks); {
			if marks[x] == 0 {
				x++
				continue
			}
			n := 1
			for n < 4 && x+n < len(marks) && marks[x+n] != 0 {
				n++
			}
			marks[x] = uint16(1 + n)
			count++
			x += n
		}
		return count
	}

	// One more interval costs 256, more than a whole diagonal's
	// length. A prefix of 128 positions needs at most 32 intervals.
	var score [129]uint16
	var width [128]byte
	for x := len(marks) - 1; x >= 0; x-- {
		if marks[x] == 0 {
			score[x] = score[x+1]
			continue
		}
		score[x], width[x] = score[x+1]+257, 1
		for n := 2; n <= 4 && x+n <= len(marks); n++ {
			if marks[x+n-1] == 0 {
				continue
			}
			if s := score[x+n] + 256 + uint16(n); s <= score[x] {
				score[x], width[x] = s, byte(n)
			}
		}
	}
	for x := 0; x < len(marks); {
		n := int(width[x])
		if n == 0 {
			x++
			continue
		}
		marks[x] = uint16(1 + n)
		count++
		x += n
	}
	return count
}

func intervalPlan(p *Bands, mode IntervalMode) Product {
	f := Fragments{words: p.words, width: 4, last: p.ds[len(p.ds)-1] == 57}
	bands := len(p.ds)
	if f.last {
		bands--
	}
	var remap [128 * 56]uint16
	end := uint32(128 * bands)
	for i := 0; i < len(f.words); i += 3 {
		for _, v := range adjacentIDs(f.words[i:]) {
			if v < end {
				remap[v] = 1
			}
		}
	}
	count := 0
	for j := range bands {
		count += markIntervals(remap[128*j:128*(j+1)], mode)
	}
	f.starts = make([]uint16, 0, count)
	var total uint16
	for j := 0; j < int(end); {
		if remap[j] < 2 {
			j++
			continue
		}
		n := int(remap[j]) - 1
		x := j & 127
		y := x + int(p.ds[j>>7])
		if mode == FreeFour {
			f.starts = append(f.starts, uint16(x|y<<8))
		} else {
			f.starts = append(f.starts, uint16(x|(y&127)<<7|(n-1)<<14))
		}
		for range n {
			remap[j] = total
			j++
			total++
		}
	}
	for i := 0; i < len(f.words); i += 3 {
		ids := adjacentIDs(f.words[i:])
		for j, v := range ids {
			if v < end {
				ids[j] = uint32(remap[v])
			} else {
				ids[j] = uint32(total) + (v - end)
			}
		}
		a := ids[0] | ids[1]<<11
		b := ids[2] | ids[3]<<12
		c := ids[4] | ids[5]<<12
		d := ids[6] | ids[7]<<12
		f.words[i], f.words[i+1], f.words[i+2] = a|b<<24, b>>8|c<<16, c>>16|d<<8
	}
	if mode == FreeFour {
		return &f
	}
	return &overlapPlan{Fragments: f, slots: int(total)}
}

type overlapPlan struct {
	Fragments
	slots int
}

// Three extra entries bound the final four-wide store even if only
// one slot is retained. The optional distance-57 suffix overwrites
// any excess on its left and requires no extra stores on its right.
func (p *overlapPlan) WorkLen4() int {
	n := p.slots + 3
	if p.last {
		n += 64
	}
	return 2 * n
}

func (p *overlapPlan) buildTable(w []uint32, b []int8, native bool) {
	if native {
		var ext circleRight
		copy(ext.b[:], b)
		copy(ext.b[512:], b[:57*4])
		overlapFill(&w[0], &ext.b[0], &p.starts[0], len(p.starts), p.last)
		return
	}
	rank := 0
	for i := 0; i <= len(p.starts); i++ {
		var x, y int
		step, n, keep := 1, 4, 4
		if i == len(p.starts) {
			if !p.last {
				break
			}
			y, step, n, keep = 57, 2, 64, 64
		} else {
			v := p.starts[i]
			x, y, keep = int(v&127), int(v>>7&127), 1+int(v>>14)
		}
		for t := 0; t < n; t++ {
			for j := 0; j < 4; j += 2 {
				a, c := 4*(x&127)+j, 4*(y&127)+j
				lo := int16(b[a]) + int16(b[c])
				hi := int16(b[a+1]) + int16(b[c+1])
				w[2*(rank+t)+j/2] = uint32(uint16(lo)) | uint32(hi)<<16
			}
			x += step
			y += step
		}
		rank += keep
	}
}

func (p *overlapPlan) Mul4(dst []int32, b []int8, work []uint32) error {
	if p == nil || len(p.words) == 0 || len(dst) != 4*(len(p.words)/3) || len(b) != 512 || len(work) < p.WorkLen4() {
		return ErrShape
	}
	native := quotaNative(b, work)
	p.buildTable(work, b, native)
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
