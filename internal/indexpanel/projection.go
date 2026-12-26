//go:build !armprobe || quickprobe

package indexpanel

import (
	"encoding/binary"
	"math/bits"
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

func projectionBytes(m, width int) int {
	// The product must fit an int before allocating.
	hi, lo := bits.Mul(uint(m), uint(width))
	if hi != 0 || lo > uint(^uint(0)>>1)-7 {
		return -1
	}
	return int((lo + 7) / 8)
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
