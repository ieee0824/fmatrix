//go:build !armprobe || adjacentprobe

package indexpanel

import "math"

// Adjacent uses the eight adjacent pairs of each sorted input row.
// A code is eleven bits for a pair within a quarter, thirteen for an
// arbitrary pair, and six times twelve for pairs within a half.
type Adjacent struct {
	words    []uint32
	schedule int
}

var adjacentRuns = [...]quotaRun{
	{0, 1, 31, 1, 1}, {32, 33, 31, 1, 1}, {64, 65, 31, 1, 1}, {96, 97, 31, 1, 1},
	{0, 32, 32, 32, 0}, {64, 96, 32, 32, 0}, {0, 64, 64, 64, 0},
}

func adjacentRank(x, y uint32) uint32 {
	t := y & 31
	switch {
	case x^y < 32:
		return x + (y>>5)*464 + t*(t-1)/2
	case x^y < 64:
		return x + 1984 + (y>>6)*960 + t*32
	default:
		return x + (y-1)*64
	}
}

func adjacentOrder(short, long int) [8]int {
	a := [8]int{short, long}
	n := 2
	for i := range 8 {
		if i != short && i != long {
			a[n] = i
			n++
		}
	}
	return a
}

func adjacentCode(row *[16]byte) [3]uint32 {
	var ids [8]uint32
	small, big := uint32(1<<16), uint32(0)
	for i := range 8 {
		x, y := uint32(row[2*i]), uint32(row[2*i+1])
		ids[i] = adjacentRank(x, y)
		priority := (x^y)<<3 | uint32(i)
		small, big = min(small, priority), max(big, priority)
	}
	a := adjacentOrder(int(small&7), int(big&7))
	u := ids[a[0]] | ids[a[1]]<<11
	v := ids[a[2]] | ids[a[3]]<<12
	w := ids[a[4]] | ids[a[5]]<<12
	z := ids[a[6]] | ids[a[7]]<<12
	return [3]uint32{u | v<<24, v>>8 | w<<16, w>>16 | z<<8}
}

func plainAdjacent(dst []uint32, cols []byte) bool {
	if !validColumns(cols, len(cols)/16, 128, 16) {
		return false
	}
	for i := range len(cols) / 16 {
		c := adjacentCode((*[16]byte)(cols[16*i : 16*i+16]))
		copy(dst[3*i:], c[:])
	}
	return true
}

// PackAdjacent optionally uses the SIMD converter. The scalar builder
// is a control and produces the identical row stream.
func PackAdjacent(cols []byte, m, k, d int, vector bool) (*Adjacent, error) {
	if k != 128 || d != 16 || m < 1 || m > math.MaxInt/32 || len(cols) != m*16 {
		return nil, ErrShape
	}
	p := &Adjacent{words: make([]uint32, 3*m)}
	encode := plainAdjacent
	if vector {
		encode = vectorAdjacent
	}
	if !encode(p.words, cols) {
		return nil, ErrShape
	}
	return p, nil
}

func (p *Adjacent) Schedule(loop int) *Adjacent {
	if loop < 0 || loop > 2 {
		panic("unknown adjacent schedule")
	}
	q := *p
	q.schedule = loop
	return &q
}
func (p *Adjacent) Bytes() int    { return 4 * len(p.words) }
func (p *Adjacent) WorkLen4() int { return 2 * 8128 }

func (p *Adjacent) fill(w []uint32, b []int8, native bool) {
	if native {
		for _, r := range adjacentRuns {
			quotaFill(&w[0], &b[4*r.x], &b[4*r.y], r.rows, r.width, r.step)
			w = w[2*r.width*r.rows+r.step*r.rows*(r.rows-1):]
		}
		return
	}
	// Independent of the native triangle/rectangle traversal.
	for y := uint32(1); y < 128; y++ {
		for x := uint32(0); x < y; x++ {
			at := 2 * adjacentRank(x, y)
			for lane := uint32(0); lane < 4; lane += 2 {
				i, j := 4*x+lane, 4*y+lane
				u, v := int16(b[i])+int16(b[j]), int16(b[i+1])+int16(b[j+1])
				w[at+lane/2] = uint32(uint16(u)) | uint32(v)<<16
			}
		}
	}
}

func adjacentIDs(c []uint32) [8]uint32 {
	x, y, z := c[0], c[1], c[2]
	return [8]uint32{x & 2047, x >> 11 & 8191, x>>24 | y<<8&4095, y >> 4 & 4095,
		y >> 16 & 4095, y>>28 | z<<4&4095, z >> 8 & 4095, z >> 20}
}

func (p *Adjacent) Mul4(dst []int32, b []int8, work []uint32) error {
	if p == nil || len(p.words) == 0 || len(dst) != 4*(len(p.words)/3) || len(b) != 512 || len(work) < p.WorkLen4() {
		return ErrShape
	}
	native := quotaNative(b, work)
	p.fill(work, b, native)
	if native {
		adjacentRows(&dst[0], &p.words[0], &work[0], len(p.words)/3, p.schedule)
	} else {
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
	}
	return nil
}
