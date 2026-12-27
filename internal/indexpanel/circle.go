//go:build !armprobe || circleprobe

package indexpanel

import "math"

const circleEntries = 56*128 + 64

// Circle encodes 16 positions as one of the two alternating matchings
// around a circle. It uses the same inner product loop as Adjacent.
type Circle struct {
	words    []uint32
	schedule int
}

// The gaps not chosen for the first matching sum to 128 - total.
// If a matching of length 64 contains a 57, its other gaps are ones.
// If both do, the two long edges start on opposite parities.
func circlePhase(row *[16]byte) int {
	sum := 0
	for j := 0; j < 16; j += 2 {
		d := int(row[j+1] - row[j])
		if d == 57 && row[j]&1 != 0 {
			return 1
		}
		sum += d
	}
	if sum > 64 {
		return 1
	}
	return 0
}

func circleRank(x, d int) uint32 {
	if d == 57 {
		x >>= 1
	}
	return uint32((d-1)*128 + x)
}

func circleCode(row *[16]byte) [3]uint32 {
	start := circlePhase(row)
	var ids [8]uint32
	lo, hi := 1024, 0
	for i := range 8 {
		j := start + i*2
		x, y := int(row[j]), int(row[(j+1)&15])
		d := (y - x) & 127
		ids[i] = circleRank(x, d)
		priority := d*8 + i
		lo, hi = min(lo, priority), max(hi, priority)
	}
	a := adjacentOrder(lo&7, hi&7)
	// min d <= 8, second largest <= 29, largest <= 57.
	u := ids[a[0]] | ids[a[1]]<<11
	v := ids[a[2]] | ids[a[3]]<<12
	w := ids[a[4]] | ids[a[5]]<<12
	z := ids[a[6]] | ids[a[7]]<<12
	return [3]uint32{u | v<<24, v>>8 | w<<16, w>>16 | z<<8}
}

func plainCircle(dst []uint32, cols []byte) bool {
	if !validColumns(cols, len(cols)/16, 128, 16) {
		return false
	}
	for i := range len(cols) / 16 {
		c := circleCode((*[16]byte)(cols[16*i : 16*i+16]))
		copy(dst[3*i:], c[:])
	}
	return true
}

// PackCircle takes the strictly increasing column positions of each row.
func PackCircle(cols []byte, m, k, d int, vector bool) (*Circle, error) {
	if k != 128 || d != 16 || m < 1 || m > math.MaxInt/32 || len(cols) != m*16 {
		return nil, ErrShape
	}
	p := &Circle{words: make([]uint32, 3*m)}
	encode := plainCircle
	if vector {
		encode = vectorCircle
	}
	if !encode(p.words, cols) {
		return nil, ErrShape
	}
	return p, nil
}

func (p *Circle) Schedule(loop int) *Circle {
	if loop < 0 || loop > 2 {
		panic("unknown circle schedule")
	}
	q := *p
	q.schedule = loop
	return &q
}

func (p *Circle) Bytes() int    { return 4 * len(p.words) }
func (p *Circle) WorkLen4() int { return 2 * circleEntries }

// A short prefix repeated after B turns the diagonals into contiguous
// loads. The final ARM64 deinterleave also reads the unused odd lane.
type circleRight struct {
	_ [0]uint32
	b [185 * 4]int8
}

func fillCircle(w []uint32, b []int8, native bool) {
	if native {
		var ext circleRight
		copy(ext.b[:], b)
		copy(ext.b[512:], b[:57*4])
		circleFill(&w[0], &ext.b[0])
		return
	}
	for id := range circleEntries {
		x, d := id%128, 1+id/128
		if d == 57 {
			x *= 2
		}
		y := (x + d) & 127
		for j := 0; j < 4; j += 2 {
			a, c := 4*x+j, 4*y+j
			lo := int16(b[a]) + int16(b[c])
			hi := int16(b[a+1]) + int16(b[c+1])
			w[2*id+j/2] = uint32(uint16(lo)) | uint32(hi)<<16
		}
	}
}

func (p *Circle) Mul4(dst []int32, b []int8, work []uint32) error {
	if p == nil || len(p.words) == 0 || len(dst) != 4*(len(p.words)/3) || len(b) != 512 || len(work) < p.WorkLen4() {
		return ErrShape
	}
	native := quotaNative(b, work)
	fillCircle(work, b, native)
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
