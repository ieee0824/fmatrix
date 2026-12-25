//go:build armprobe || chainbench

package blockdot

import "math"

type ScaleRule uint8

const (
	ScalePositions ScaleRule = iota
	ScaleLookup
	ScaleMultiply
)

// Scale4 specializes CSR for rows with at most one nonzero value.
// Empty rows are allowed. Positions store 16-bit column indices.
// The two mask variants have identical streams and address arithmetic.
type Scale4 struct {
	k    int
	rule ScaleRule
	data []uint16
	rows []uint32 // count << 8 | coefficient byte
}

func (p *Scale4) Bytes() int    { return 4*len(p.rows) + 2*len(p.data) }
func (p *Scale4) WorkLen4() int { return 0 }

// TryScale4 returns nil if the caller should use its regular fallback.
// Restrict all three controls to the same domain of full quads.
func TryScale4(a []int8, m, k int, rule ScaleRule) *Scale4 {
	if !panelShape(m, k) || rule > ScaleMultiply || k > 16384 || k%4 != 0 ||
		len(a)/k != m || len(a)%k != 0 || len(a) > (math.MaxInt-4*m)/2 {
		return nil
	}
	count := 0
	for i := range m {
		row := a[i*k : (i+1)*k]
		v := int8(0)
		last := -1
		for j, t := range row {
			if t == 0 {
				continue
			}
			if v != 0 && v != t {
				return nil
			}
			v = t
			if rule == ScalePositions || j/4 != last {
				count++
			}
			last = j / 4
		}
	}
	p := &Scale4{k: k, rule: rule, data: make([]uint16, count), rows: make([]uint32, m)}
	at := 0
	for i := range m {
		row := a[i*k : (i+1)*k]
		start := at
		v := int8(0)
		for j, t := range row {
			if t == 0 {
				continue
			}
			v = t
			if rule == ScalePositions {
				p.data[at] = uint16(j)
				at++
				continue
			}
			base := uint16(j&^3) << 2
			if at == start || p.data[at-1]&^15 != base {
				p.data[at] = base
				at++
			}
			p.data[at-1] |= 1 << (j & 3)
		}
		p.rows[i] = uint32(at-start)<<8 | uint32(uint8(v))
	}
	return p
}

// Replicate bit i at byte i using one carry-free integer product.
func scaleBits(mask uint16) uint32 {
	return (uint32(mask&15) * 0x204081) & 0x01010101
}

func (p *Scale4) valid(dst []int32, b []int8) bool {
	return p != nil && p.k > 0 && len(b) == 4*p.k && len(dst) == 4*len(p.rows)
}

func (p *Scale4) MulGo4(dst []int32, b []int8, _ []uint32) error {
	if !p.valid(dst, b) {
		return ErrShape
	}
	at := 0
	for i, h := range p.rows {
		var s [4]int32
		end := at + int(h>>8)
		v := int8(h)
		for _, t := range p.data[at:end] {
			if p.rule == ScalePositions {
				flexAdd(&s, v, b[4*int(t):])
				continue
			}
			base := int(t &^ 15)
			vec := scaleBits(t) * uint32(uint8(v))
			for j := range 4 {
				flexAdd(&s, int8(vec), b[base+4*j:])
				vec >>= 8
			}
		}
		copy(dst[4*i:4*i+4], s[:])
		at = end
	}
	return nil
}
