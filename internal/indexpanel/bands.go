//go:build !armprobe || bandprobe

package indexpanel

import (
	"math"
	"math/bits"
)

// BandPolicy chooses which 128-entry diagonals of the circular sum
// table to keep. Distance 57 is only 64 entries (even starts).
type BandPolicy uint8

const (
	BandTrim   BandPolicy = iota // use exactly the same pairs as Circle
	BandRadius                   // minimize the largest distance in each row
	BandCover                    // jointly minimize the stored table
)

// Bands holds 12 bytes per row and one byte per selected distance.
type Bands struct {
	words []uint32
	ds    []byte
	exact bool
}

const bandLimit = 1<<57 - 1

func bandWeight(s uint64) int {
	return 2*bits.OnesCount64(s) - int(s>>56)
}

// A row needs every vertex on either one side or the other. This is
// equivalent to covering all edges between the two sides. Common
// vertices are mandatory. Zero means that orientation is inadmissible.
type bandGraph struct {
	edges [57]uint64
	fixed uint64
	best  uint64
	left  int
}

func (g *bandGraph) add(a, b uint64) {
	if a == 0 || b == 0 {
		g.fixed |= a | b
		return
	}
	g.fixed |= a & b
	a &^= g.fixed
	b &^= g.fixed
	if a == 0 || b == 0 {
		return
	}
	for x := a; x != 0; x &= x - 1 {
		g.edges[bits.TrailingZeros64(x)] |= b
	}
	for x := b; x != 0; x &= x - 1 {
		g.edges[bits.TrailingZeros64(x)] |= a
	}
}

// Include the highest-degree vertex or exclude it and take all its
// neighbors. Each edge in a greedy matching requires a distinct
// selected endpoint. Even the half-sized last band is charged at most
// once. On exhaustion the incumbent remains a valid cover.
func (g *bandGraph) search(active, taken uint64) bool {
	room := bandWeight(g.best) - bandWeight(taken)
	if room <= 0 {
		return true
	}
	if g.left == 0 {
		return false
	}
	g.left--
	degree, v, matched := 0, 0, uint64(0)
	for rest := active; rest != 0; rest &= rest - 1 {
		i := bits.TrailingZeros64(rest)
		ns := g.edges[i] & active
		if count := bits.OnesCount64(ns); count > degree {
			degree, v = count, i
		}
		bit := uint64(1) << i
		if ns &^= matched; bit&matched == 0 && ns != 0 {
			matched |= bit | (ns & -ns)
		}
	}
	if degree == 0 {
		g.best = taken
		return true
	}
	if bits.OnesCount64(matched)-int(matched>>56) >= room {
		return true
	}
	active &^= uint64(1) << v
	if !g.search(active, taken|uint64(1)<<v) {
		return false
	}
	all := g.edges[v] & active
	return g.search(active&^all, taken|all)
}

func bandMask(row *[16]byte, start int) uint64 {
	var mask uint64
	long := 0
	for j := start; j < 16; j += 2 {
		x := row[j]
		d := (row[(j+1)&15] - x) & 127
		if d > 32 {
			long++
			if long > 1 || d > 57 || (d == 57 && x&1 != 0) {
				return 0
			}
		}
		mask |= uint64(1) << (d - 1)
	}
	// At least one gap is <=15 since the other phase uses >=8.
	return mask
}

func chooseBands(cols []byte, policy BandPolicy) (uint64, bool) {
	var trim, short uint64
	var g bandGraph
	for i := 0; i < len(cols); i += 16 {
		row := (*[16]byte)(cols[i : i+16])
		start := circlePhase(row)
		a := bandMask(row, start)
		trim |= a
		if policy == BandTrim {
			continue
		}
		b := bandMask(row, 1-start)
		if b != 0 && bits.Len64(b) < bits.Len64(a) {
			short |= b
		} else {
			short |= a
		}
		if policy == BandCover {
			g.add(a, b)
		}
	}
	if policy == BandTrim {
		return trim, false
	}
	if policy == BandRadius {
		return short, false
	}
	g.best = short
	if bandWeight(trim) < bandWeight(short) {
		g.best = trim
	}
	g.left = 4096
	exact := g.search(bandLimit&^g.fixed, g.fixed)
	return g.best, exact
}

func bandCode(row *[16]byte, start int, offsets *[58]uint32) [3]uint32 {
	var ids [8]uint32
	lo, hi := 1024, 0
	for i := range 8 {
		j := start + 2*i
		x := int(row[j])
		d := (int(row[(j+1)&15]) - x) & 127
		if d == 57 {
			x >>= 1
		}
		ids[i] = offsets[d] + uint32(x)
		lo, hi = min(lo, d*8+i), max(hi, d*8+i)
	}
	a := adjacentOrder(lo&7, hi&7)
	u := ids[a[0]] | ids[a[1]]<<11
	v := ids[a[2]] | ids[a[3]]<<12
	w := ids[a[4]] | ids[a[5]]<<12
	z := ids[a[6]] | ids[a[7]]<<12
	return [3]uint32{u | v<<24, v>>8 | w<<16, w>>16 | z<<8}
}

// PackBands retains the same 11/13/12-bit fields as PackCircle.
// Deleting bands in order can only lower the numerical addresses.
func PackBands(cols []byte, m, k, d int, policy BandPolicy) (*Bands, error) {
	if k != 128 || d != 16 || m < 1 || m > math.MaxInt/32 || len(cols) != 16*m ||
		policy > BandCover || !validColumns(cols, m, k, d) {
		return nil, ErrShape
	}
	used, exact := chooseBands(cols, policy)
	p := &Bands{words: make([]uint32, 3*m), ds: make([]byte, 0, bits.OnesCount64(used)), exact: exact}
	var offsets [58]uint32
	for s := used; s != 0; s &= s - 1 {
		v := bits.TrailingZeros64(s) + 1
		offsets[v] = uint32(len(p.ds)) * 128
		p.ds = append(p.ds, byte(v))
	}
	for i := range m {
		row := (*[16]byte)(cols[16*i : 16*i+16])
		start := circlePhase(row)
		if policy != BandTrim {
			a := bandMask(row, start)
			if policy == BandCover {
				if a&^used != 0 {
					start = 1 - start
				}
			} else if b := bandMask(row, 1-start); b != 0 && bits.Len64(b) < bits.Len64(a) {
				start = 1 - start
			}
		}
		code := bandCode(row, start, &offsets)
		copy(p.words[3*i:], code[:])
	}
	return p, nil
}

// Optimal is true only when the restricted cover search was completed.
func (p *Bands) Optimal() bool { return p.exact }
func (p *Bands) Bytes() int    { return len(p.words)*4 + len(p.ds) }
func (p *Bands) WorkLen4() int {
	n := len(p.ds) * 256
	if p.ds[len(p.ds)-1] == 57 {
		n -= 128
	}
	return n
}

func (p *Bands) fill(work []uint32, b []int8, native bool) {
	if native {
		var ext circleRight
		copy(ext.b[:], b)
		copy(ext.b[512:], b[:57*4])
		bandFill(&work[0], &ext.b[0], &p.ds[0], len(p.ds))
		return
	}
	i := 0
	for _, d := range p.ds {
		step := 1
		if d == 57 {
			step = 2
		}
		for x := 0; x < 128; x += step {
			y := (x + int(d)) & 127
			for j := 0; j < 4; j += 2 {
				lo := int16(b[4*x+j]) + int16(b[4*y+j])
				hi := int16(b[4*x+j+1]) + int16(b[4*y+j+1])
				work[i] = uint32(uint16(lo)) | uint32(hi)<<16
				i++
			}
		}
	}
}

func (p *Bands) Mul4(dst []int32, b []int8, work []uint32) error {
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
