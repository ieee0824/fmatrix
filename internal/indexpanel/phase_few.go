//go:build !armprobe || fewprobe

package indexpanel

import "math/bits"

// FewPhases applies when no more than sixteen distinct circular starts
// occur. Each start fixes one point. The other 23 possible positions give
// two half tables of width eight, then one ordinary table of width seven.
type FewPhases struct {
	rows     Phases
	bins     [16]byte
	rotation byte
	batch    int
}

func (p *FewPhases) Bytes() int    { return 17 + p.rows.Bytes() }
func (p *FewPhases) WorkLen4() int { return (256 + 128*p.batch) * 3 / 2 }

func fewScore(bins *[16]byte, batch int) (int, int) {
	doubles, ops, stages := 0, 0, 0
	for i, v := range bins {
		if v == 0 {
			continue
		}
		count := bits.OnesCount8(v)
		stages += (count + batch - 1) / batch
		ops += 128*count + 1
		doubles++
		if bins[(i+15)&15] == 0 {
			doubles++
		}
	}
	// No break in the cycle. Its first center has to be re-created.
	if doubles == 16 {
		all := true
		for _, v := range bins {
			if v == 0 {
				all = false
				break
			}
		}
		if all {
			doubles++
		}
	}
	return ops + 134*doubles, stages
}

func (p *FewPhases) first() int {
	for i, v := range p.bins {
		if v == 0 {
			return (i + 1) & 15
		}
	}
	return 0
}

func (p *FewPhases) choose(starts *[16]byte) {
	var best, passes int
	for r := range 8 {
		var bins [16]byte
		for i, x := range starts {
			bins[i] = x>>r | starts[(i+1)&15]<<(8-r)
		}
		charge, stages := fewScore(&bins, p.batch)
		if r == 0 || charge < best || charge == best && stages < passes {
			p.rotation, p.bins = byte(r), bins
			best, passes = charge, stages
		}
	}
}

func fewCode(m uint32, t int, prefix uint32) uint32 {
	a, s := phaseSigned(m, 8-t, 16-t)
	b, h := phaseSigned(m, 16-t, 24-t)
	k := 7 - t
	ext := ((m >> 1) & ((1 << k) - 1)) | ((m >> (24 - t)) << k)
	return prefix | a | b<<8 | ext<<17 | s<<26 | h<<27
}

// PackFewPhases accepts batch 1 or 4. Batch 4 can use one tag scan
// for four starts from the same bin, at the expense of a larger P.
func PackFewPhases(cols []byte, m, k, d, batch int) (*FewPhases, error) {
	if (batch != 1 && batch != 4) || k != 128 || d != 16 || !validColumns(cols, m, k, d) {
		return nil, ErrShape
	}
	p := &FewPhases{rows: Phases{data: make([]uint32, m), mode: Plane6}, batch: batch}
	var starts [16]byte
	count := 0
	for i := range m {
		x, mask, ok := foldMask((*[16]byte)(cols[16*i:]))
		if !ok {
			return nil, ErrShape
		}
		if starts[x/8]&(1<<(x&7)) == 0 {
			count++
			if count > 16 {
				return nil, ErrShape
			}
			starts[x/8] |= 1 << (x & 7)
		}
		p.rows.data[i] = uint32(x)<<24 | mask
	}
	p.choose(&starts)
	var routes [128]uint32
	first, tag := p.first(), 0
	for step := range 16 {
		i := (first + step) & 15
		for v := p.bins[i]; v != 0; tag++ {
			for j := 0; j < batch && v != 0; j++ {
				t := bits.TrailingZeros8(v)
				routes[8*i+t] = uint32(tag)<<28 | uint32(j)<<24
				v &= v - 1
			}
		}
	}
	for i, v := range p.rows.data {
		off := (int(v>>24) - int(p.rotation)) & 127
		p.rows.data[i] = fewCode(v&0xffffff, off&7, routes[off])
	}
	for i := 0; i+32 <= m; i += 32 {
		phaseTranspose((*[32]uint32)(p.rows.data[i:]))
	}
	return p, nil
}

func (p *FewPhases) center(w []uint32, b []int8, i int) {
	x := 8*i + int(p.rotation)
	total := phaseInput(b, x)
	for j := 1; j < 8; j++ {
		total += phaseInput(b, x+j)
	}
	phaseGroup(w, b, 128*(i&1), total, x, 7, 0, 0, true)
}

// Mul4 builds the two D tables in alternating slots so adjacent bins
// can reuse one table. The tag scan writes to the original output rows.
func (p *FewPhases) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || len(p.rows.data) == 0 || len(b) != 512 || len(w) < p.WorkLen4() || len(dst) != 4*len(p.rows.data) {
		return ErrShape
	}
	first, tag := p.first(), uint32(0)
	for step := range 16 {
		i := (first + step) & 15
		if p.bins[i] == 0 {
			continue
		}
		if step == 0 || p.bins[(i+15)&15] == 0 {
			p.center(w, b, i+1)
		}
		p.center(w, b, i+2)
		layout := phaseLayout{d0: 128 * ((i + 1) & 1), d1: 128 * (i & 1), outer: 256}
		z := (phaseGet(w, 0)+phaseGet(w, 128)+1)>>1 + phaseBias
		x := int(p.rotation) + 8*i
		for v := p.bins[i]; v != 0; tag++ {
			for j := 0; j < p.batch && v != 0; j++ {
				t := bits.TrailingZeros8(v)
				phaseGroup(w, b, 256+128*j, z+phaseInput(b, x+t), x+t+1, 7-t, x+24, t, false)
				v &= v - 1
			}
			p.rows.output(dst, w, tag, layout, nil)
		}
	}
	return nil
}
