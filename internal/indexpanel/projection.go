//go:build !armprobe

package indexpanel

import (
	"encoding/binary"
	"math"
)

// Projection keeps actual independent columns of the left matrix.
// No assumptions about how the column constraints arise are needed.
type Projection struct {
	m, k, rank, groups int
	words              []uint32
	bits               []byte
	terms              []projectionTerm
	offsets            []uint16
	paired             bool
}
type projectionTerm struct {
	col, scale uint16
}
type projectionInput struct {
	m, k, d int
	cols    []byte
	offsets []int
}

func (a projectionInput) row(i int) []byte {
	if a.offsets != nil {
		return a.cols[a.offsets[i]:a.offsets[i+1]]
	}
	return a.cols[i*a.d : (i+1)*a.d]
}

// PackProjection accepts sorted, strictly increasing byte positions,
// d per row. A usable plan has affine dimension at most 32 and at most
// 16 independent bits in each table. Compact plans use q bits per row.
// A constant matrix does not need any row bits.
func PackProjection(cols []byte, m, k, d, groups int, compact bool) (*Projection, error) {
	if !validColumns(cols, m, k, d) {
		return nil, ErrShape
	}
	return projectionInput{m: m, k: k, d: d, cols: cols}.pack(groups, compact)
}

// PackProjectionCSR additionally permits varying row degrees, including
// empty rows. Offsets is the m+1 slice of boundaries in cols.
func PackProjectionCSR(cols []byte, offsets []int, k, groups int, compact bool) (*Projection, error) {
	m := len(offsets) - 1
	if m < 1 || m > math.MaxInt/32 || k < 1 || k > 256 || offsets[0] != 0 || offsets[m] != len(cols) {
		return nil, ErrShape
	}
	for i := 0; i < m; i++ {
		lo, hi := offsets[i], offsets[i+1]
		if hi < lo || hi > len(cols) || hi-lo > k {
			return nil, ErrShape
		}
		prev := -1
		for _, x := range cols[lo:hi] {
			if int(x) <= prev || int(x) >= k {
				return nil, ErrShape
			}
			prev = int(x)
		}
	}
	return projectionInput{m: m, k: k, d: -1, cols: cols, offsets: offsets}.pack(groups, compact)
}

func (a projectionInput) pack(g int, compact bool) (*Projection, error) {
	if g < 1 || g > 5 {
		return nil, ErrShape
	}
	c, err := a.fit()
	if err != nil || len(c.free) > 16*g {
		return nil, ErrShape
	}
	q := len(c.free)
	p := &Projection{m: a.m, k: a.k, rank: q, groups: min(g, q), offsets: make([]uint16, q+2)}
	forms := append(c.basis, c.offset())
	nnz := 0
	for _, r := range forms {
		for _, x := range c.active {
			if r[x].Sign() != 0 {
				nnz++
			}
		}
	}
	// Zero residues are harmless and still counted as stored terms.
	p.terms = make([]projectionTerm, 0, nnz)
	for i, r := range forms {
		for _, x := range c.active {
			if r[x].Sign() != 0 {
				p.terms = append(p.terms, projectionTerm{uint16(x), projectionResidue(&r[x])})
			}
		}
		p.offsets[i+1] = uint16(len(p.terms))
	}
	if q == 0 {
		return p, nil
	}
	var selectBit [256]uint32
	for i, j := range c.free {
		selectBit[j] = 1 << i
	}
	if compact {
		size := projectionBytes(a.m, q)
		if size < 0 {
			return nil, ErrShape
		}
		p.bits = make([]byte, size)
	} else {
		p.words = make([]uint32, a.m)
	}
	at, shift := 0, 0
	var acc uint64
	for i := range a.m {
		var v uint32
		for _, x := range a.row(i) {
			v |= selectBit[x]
		}
		if !compact {
			p.words[i] = v
			continue
		}
		acc |= uint64(v) << shift
		shift += q
		if shift >= 32 {
			binary.LittleEndian.PutUint32(p.bits[at:], uint32(acc))
			shift -= 32
			at += 4
			acc >>= 32
		}
	}
	for ; at < len(p.bits); at++ {
		p.bits[at] = byte(acc)
		acc >>= 8
	}
	return p, nil
}

// Paired returns an independent view over the same read-only bytes.
// On supported arm64 widths it extracts table indices for two rows at
// once, straight from the input. Other widths use the regular scan.
func (p *Projection) Paired() *Projection {
	q := *p
	q.paired = true
	return &q
}

func (p *Projection) Dimension() int { return p.rank }
func (p *Projection) Bytes() int {
	return 4*len(p.words) + len(p.bits) + 4*len(p.terms) + 2*len(p.offsets)
}
func (p *Projection) WorkLen4() int {
	q, g := p.rank, p.groups
	if g == 0 {
		return 0
	}
	return 2 * ((g + q%g) << (q / g))
}

// Evaluate an affine coefficient vector in four independent, wrapping
// uint16 lanes. The true final result is in [-32768,32512] for k<=256.
func (p *Projection) form(b []int8, row int) uint64 {
	var t [4]uint32
	for _, term := range p.terms[p.offsets[row]:p.offsets[row+1]] {
		z := (*[4]int8)(b[4*int(term.col):])
		for c := range 4 {
			t[c] += uint32(term.scale) * uint32(z[c])
		}
	}
	return uint64(uint16(t[0])) | uint64(uint16(t[1]))<<16 | uint64(uint16(t[2]))<<32 | uint64(uint16(t[3]))<<48
}

func (p *Projection) tables(b []int8, w []uint32, starts, widths *[5]int) {
	at, base := 0, 0
	var diff [16]uint64
	for j := range p.groups {
		width := (p.rank + j) / p.groups
		starts[j], widths[j] = base, width
		seed := uint64(0)
		if j == p.groups-1 {
			seed = p.form(b, p.rank)
		}
		for h := range width {
			diff[h] = p.form(b, at+h)
		}
		block := w[2*base : 2*(base+(1<<width))]
		if width < 2 || !roundBlockNative(block, seed, &diff[0], width, false) {
			roundBlockGo(block, seed, diff[:width], false)
		}
		at += width
		base += 1 << width
	}
}

func projectStore(dst []int32, value uint64) {
	out := (*[4]int32)(dst)
	for j := range 4 {
		out[j] = int32(int16(value >> (16 * j)))
	}
}

func (p *Projection) mulRows(dst []int32, words, w []uint32, starts, widths *[5]int) {
	if projectNative(dst, words, w, p.groups, starts, widths) {
		return
	}
	for i, x := range words {
		var sum uint64
		for j := range p.groups {
			index := starts[j] + int(x&(1<<widths[j]-1))
			sum = roundAdd(sum, roundEntry(w, index), false)
			x >>= widths[j]
		}
		projectStore(dst[4*i:], sum)
	}
}

func (p *Projection) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m < 1 || len(dst) != p.m*4 || len(b) != 4*p.k || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if p.rank == 0 {
		value := p.form(b, 0)
		for i := range p.m {
			projectStore(dst[4*i:], value)
		}
		return nil
	}
	var starts, widths [5]int
	p.tables(b, w, &starts, &widths)
	done := 0
	if p.paired {
		done = p.pairedScan(dst, w)
		if done == p.m {
			return nil
		}
	}
	if len(p.words) > 0 {
		p.mulRows(dst[4*done:], p.words[done:], w, &starts, &widths)
		return nil
	}
	// Consecutive packed rows, including a possible partial final byte.
	var block [64]uint32
	mask := uint64(1)<<p.rank - 1
	var acc uint64
	available, at := 0, done*p.rank/8
	for i := done; i < p.m; i += len(block) {
		count := min(len(block), p.m-i)
		for j := range count {
			for available < p.rank {
				if at+4 <= len(p.bits) {
					acc |= uint64(binary.LittleEndian.Uint32(p.bits[at:])) << available
					at += 4
					available += 32
				} else {
					acc |= uint64(p.bits[at]) << available
					at++
					available += 8
				}
			}
			block[j] = uint32(acc & mask)
			acc >>= p.rank
			available -= p.rank
		}
		p.mulRows(dst[4*i:], block[:count], w, &starts, &widths)
	}
	return nil
}
