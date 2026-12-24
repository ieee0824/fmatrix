package blockdot

import (
	"math"

	"fmatrix/rowspan"
)

// Each bit represents four consecutive coefficients. No four-byte
// read crosses the last row, even on an unaligned or odd-length input.
func occupied4(mask []uint32, row []int8) {
	clear(mask)
	i := 0
	for ; i+4 <= len(row); i += 4 {
		if row[i]|row[i+1]|row[i+2]|row[i+3] != 0 {
			mask[i/128] |= 1 << uint((i/4)&31)
		}
	}
	for ; i < len(row); i++ {
		if row[i] != 0 {
			mask[i/128] |= 1 << uint((i/4)&31)
		}
	}
}

// PackCover4 minimizes retained words subject to no exceptions. The
// representation is a subset of Patch4. Keep the existing full-size
// row segments on every architecture for comparison and replay.
func PackCover4(src []int8, m, k int) (*Patch4, error) {
	if !validShared(src, m, k) || !panelShape(m, k) || m > (math.MaxInt/4-k-1)/(k+32) {
		return nil, ErrShape
	}
	p := &Patch4{Slice4: Slice4{m: m, k: k, slots: naturalSlots(k)}}
	g := (p.slots + sliceSlots - 1) / sliceSlots
	p.desc = make([]uint32, m*g)
	var solver rowspan.CoverSolver
	var bits [rowspan.CoverWidth / 32]uint32
	var scratch [64]uint32
	ext := scratch[:0]
	blocks := 0
	for i := range m {
		row := src[i*k : (i+1)*k]
		for h := range g {
			part := row[2*sliceSlots*h : min(len(row), 2*sliceSlots*(h+1))]
			width := (len(part) + 3) / 4
			mask := bits[:(width+31)/32]
			occupied4(mask, part)
			c, err := solver.Select(width, mask, 4, 1)
			if err != nil {
				panic("blockdot: invalid cover mask")
			}
			blocks += c.Blocks
			last := 0
			for j, r := range c.Ranges {
				n := uint32(2 * (r.End - r.Start))
				if j+1 < len(c.Ranges) {
					n--
				}
				if j == 0 {
					p.desc[i*g+h] = denseFlag | uint32(2*r.Start)<<16 | n
				} else {
					ext = append(ext, uint32(2*(r.Start-last))<<panelPairShift|n)
				}
				last = r.End
			}
		}
	}
	if blocks == 0 {
		return p, nil
	}
	p.stride = (p.slots + 7) &^ 7
	p.outside = make([]uint32, len(ext))
	copy(p.outside, ext)
	p.dense = make([]int8, 16*blocks)
	p.writeChain(src, g)
	return p, nil
}

// MulCover4 can use an ordinary transposed B because there are no
// position-bearing exceptions. All other formats use the common decoder.
func (p *Patch4) MulCover4(dst []int32, b []int8, buf []uint32) error {
	if p == nil || p.k == 0 || len(p.pairs) > 0 || len(p.sparse) > 0 || len(b) != 4*p.k ||
		len(dst) != 4*p.m || len(buf) < p.WorkLen4() {
		return ErrShape
	}
	if p.stride == 0 {
		clear(dst)
		return nil
	}
	if p.dotCover4(dst, b, buf[:p.WorkLen4()]) {
		return nil
	}
	if err := p.Right4(b, buf); err != nil {
		return err
	}
	return p.Mul4(dst, buf)
}
