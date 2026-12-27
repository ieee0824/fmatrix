//go:build !armprobe || nestedprobe

package indexpanel

// Nested uses the same first seven disjoint pairs for both depths. The
// 12-byte control keeps its third word intact. In the 11-byte layout
// the last 24 bits are in separate halfword and byte streams.
type Nested struct {
	words    []uint32
	lo       []uint16
	hi       []byte
	m, pairs int
}

// The first eight runs are triangles on 14,14,15,14,14,15,21,21
// points. The following rectangles combine these into five groups,
// then three balanced groups. Only depth eight uses the final two.
var nestedRuns = [...]quotaRun{
	{0, 1, 13, 1, 1}, {14, 15, 13, 1, 1}, {28, 29, 14, 1, 1},
	{43, 44, 13, 1, 1}, {57, 58, 13, 1, 1}, {71, 72, 14, 1, 1},
	{86, 87, 20, 1, 1}, {107, 108, 20, 1, 1},
	{0, 14, 14, 14, 0}, {43, 57, 14, 14, 0}, {86, 107, 21, 21, 0},
	{0, 28, 15, 28, 0}, {43, 71, 15, 28, 0},
	{0, 43, 43, 43, 0}, {0, 86, 42, 86, 0},
}

type nestedRanks struct {
	start [4][128]byte
	bias  [4][128]uint16
}

func (h *nestedRanks) init() {
	level, at := 0, 0
	for j, r := range nestedRuns {
		switch j {
		case 8, 11, 13:
			level++
			h.start[level] = h.start[level-1]
		}
		for i := r.x; i < r.y+r.rows; i++ {
			h.start[level][i] = byte(r.x)
		}
		for i := range r.rows {
			h.bias[level][r.y+i] = uint16(at - r.x)
			at += r.width + i*r.step
		}
	}
}

// x and y may already have been eligible in an earlier round. The
// earliest common group identifies the run to use. At the final
// level both new rectangles start at zero and have disjoint y ranges.
func (h *nestedRanks) rank(x, y byte) uint32 {
	level := 0
	for x < h.start[level][y] {
		level++
	}
	return uint32(h.bias[level][y]) + uint32(x)
}

func (h *nestedRanks) take(row []byte, out []uint32, level int) []byte {
	read, write := 0, 0
	for len(out) > 0 {
		x, y := row[read], row[read+1]
		if x < h.start[level][y] {
			row[write] = x
			write++
			read++
			continue
		}
		out[0] = h.rank(x, y)
		out = out[1:]
		read += 2
	}
	return row[:write+copy(row[write:], row[read:])]
}

func (h *nestedRanks) encode(row [16]byte, pairs int) (uint32, uint32, uint32) {
	var a [7]uint32
	s := h.take(row[:], a[:4], 0)
	s = h.take(s, a[4:6], 1)
	s = h.take(s, a[6:], 2)
	tail := uint32(s[0]) | uint32(s[1])<<7
	if pairs == 8 {
		tail = h.rank(s[0], s[1])
	}
	// Each ID stays wholly within one of the 32, 32, 24 bit words.
	return a[0] | a[1]<<10 | a[6]<<20, a[2] | a[4]<<10 | a[5]<<21, a[3] | tail<<10
}

func PackNested(cols []byte, m, k, d, pairs int, narrow bool) (*Nested, error) {
	if k != 128 || d != 16 || (pairs != 7 && pairs != 8) || !validColumns(cols, m, k, d) {
		return nil, ErrShape
	}
	p := &Nested{m: m, pairs: pairs}
	stride := 3
	if narrow {
		stride = 2
		p.lo, p.hi = make([]uint16, m), make([]byte, m)
	}
	p.words = make([]uint32, stride*m)
	var h nestedRanks
	h.init()
	for i := range m {
		x, y, v := h.encode([16]byte(cols[16*i:16*i+16]), pairs)
		p.words[i*stride], p.words[i*stride+1] = x, y
		if narrow {
			p.lo[i], p.hi[i] = uint16(v), byte(v>>16)
		} else {
			p.words[i*stride+2] = v
		}
	}
	return p, nil
}

func (p *Nested) Bytes() int { return 4*len(p.words) + 2*len(p.lo) + len(p.hi) }
func (p *Nested) WorkLen4() int {
	if p.pairs == 7 {
		return 2 * 2667
	}
	return 2 * 8128
}

func (p *Nested) fill(w []uint32, b []int8, native bool) {
	n := 13
	if p.pairs == 8 {
		n = 15
	}
	for _, r := range nestedRuns[:n] {
		if native {
			quotaFill(&w[0], &b[4*r.x], &b[4*r.y], r.rows, r.width, r.step)
			w = w[2*r.width*r.rows+r.step*r.rows*(r.rows-1):]
			continue
		}
		for i := range r.rows {
			for j := range r.width + i*r.step {
				for l := 0; l < 4; l += 2 {
					x, y := 4*(r.x+j)+l, 4*(r.y+i)+l
					u, v := int16(b[x])+int16(b[y]), int16(b[x+1])+int16(b[y+1])
					w[0] = uint32(uint16(u)) | uint32(v)<<16
					w = w[1:]
				}
			}
		}
	}
}

func (p *Nested) row(i int) (uint32, uint32, uint32) {
	if p.lo != nil {
		return p.words[2*i], p.words[2*i+1], uint32(p.lo[i]) | uint32(p.hi[i])<<16
	}
	return p.words[3*i], p.words[3*i+1], p.words[3*i+2]
}

func (p *Nested) scalar(dst []int32, b []int8, w []uint32) {
	for i := range p.m {
		x, y, z := p.row(i)
		a := [8]uint32{x & 1023, x >> 10 & 1023, x >> 20, y & 1023, y >> 10 & 2047, y >> 21, z & 1023, z >> 10}
		var sum [4]int32
		for _, rank := range a[:p.pairs] {
			for j := range 4 {
				sum[j] += int32(int16(w[2*int(rank)+j/2] >> (16 * (j & 1))))
			}
		}
		if p.pairs == 7 {
			for j := range 4 {
				sum[j] += int32(b[4*int(z>>10&127)+j]) + int32(b[4*int(z>>17)+j])
			}
		}
		copy(dst, sum[:])
		dst = dst[4:]
	}
}

func (p *Nested) Mul4(dst []int32, b []int8, work []uint32) error {
	if p == nil || p.m < 1 || len(dst) != 4*p.m || len(b) != 512 || len(work) < p.WorkLen4() {
		return ErrShape
	}
	native := quotaNative(b, work)
	p.fill(work, b, native)
	if native {
		var lo *uint16
		var hi *byte
		if p.lo != nil {
			lo, hi = &p.lo[0], &p.hi[0]
		}
		nestedRows(&dst[0], &b[0], &p.words[0], &work[0], p.m, p.pairs, lo, hi)
	} else {
		p.scalar(dst, b, work)
	}
	return nil
}
