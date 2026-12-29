package rowtrie

import (
	"encoding/binary"
	"math"
)

// WorkLen returns the number of int64 values needed for a tile of n
// columns, or -1 for invalid arguments. WorkLen(1) is always sufficient.
func (p *Matrix) WorkLen(n int) int {
	if p == nil || n < 1 {
		return -1
	}
	if p.peak == 0 {
		return 0
	}
	if n > math.MaxInt/(1+p.peak) {
		return -1
	}
	return n * (1 + p.peak)
}

// Mul writes p*b in row-major order. The right matrix has n columns.
// Inputs, output and work must not overlap. Operations use int64 arithmetic,
// i.e. exact residues modulo 2^64; signed results are exact if representable.
// A shorter workspace automatically splits the right matrix into tiles.
// No allocation is required for a valid call.
func (p *Matrix) Mul(dst, b []int64, n int, work []int64) error {
	if p == nil || p.rows < 1 || p.cols < 1 || n < 1 || len(b)/p.cols != n || len(b)%p.cols != 0 ||
		len(dst)/p.rows != n || len(dst)%p.rows != 0 || len(work) < p.WorkLen(1) {
		return ErrShape
	}
	if p.clearOutput {
		clear(dst)
	}
	if p.peak == 0 {
		return nil
	}
	tile := min(n, len(work)/(p.peak+1))
	for start := 0; start < n; {
		size := min(n-start, tile)
		p.apply(dst, b, n, start, size, work)
		start += size
	}
	return nil
}

func (p *Matrix) apply(dst, b []int64, n, start, w int, work []int64) {
	termAt, edgeAt := 0, 0
	for _, d := range p.blocks {
		for _, t := range p.terms[termAt:d.endTerm] {
			at := t.column*n + start
			row := b[at : at+w]
			if t.value != 1 {
				tmp := work[:w]
				for j, x := range row {
					tmp[j] = x * t.value
				}
				row = tmp
			}
			for _, e := range p.edges[edgeAt:t.end] {
				pos := int(e.dst) * w
				value := work[pos : pos+w]
				if e.src == 0 {
					copy(value, row)
				} else {
					old := int(e.src) * w
					prev := work[old : old+w]
					for j, x := range row {
						value[j] = prev[j] + x
					}
				}
			}
			edgeAt = t.end
		}
		termAt = d.endTerm
		cursor := d.offset
		for i := range p.rows {
			var id int
			switch d.width {
			case 1:
				id = int(p.ids[cursor])
			case 2:
				id = int(binary.LittleEndian.Uint16(p.ids[cursor:]))
			case 4:
				id = int(binary.LittleEndian.Uint32(p.ids[cursor:]))
			}
			cursor += d.width
			if id == 0 {
				continue
			}
			src := work[id*w : (id+1)*w]
			at := i*n + start
			out := dst[at : at+w]
			if d.first == copyRows || d.first >= 0 && p.first[d.first+i/8]&(1<<(i%8)) != 0 {
				copy(out, src)
			} else {
				for j, x := range src {
					out[j] += x
				}
			}
		}
	}
}
