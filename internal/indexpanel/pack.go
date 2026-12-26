// Package indexpanel packs a binary matrix by the local column numbers
// required by 32 rows at a time. The right operand has four signed bytes
// per column of the left matrix. All outputs are exact signed int32 sums.
package indexpanel

import (
	"errors"
	"math"
	"slices"
)

var ErrShape = errors.New("indexpanel: incompatible shape or matrix values")

type Strategy uint8

const (
	// Minimum minimizes the retained selectors, descriptors and right scratch together.
	Minimum Strategy = iota
	// Longest always uses the widest legal next interval.
	Longest
	// Bytes keeps Minimum's exact cuts, storing one byte per selector.
	Bytes
)

type panel struct {
	width uint8
	slots uint8
}

type Plan struct {
	m, k    int
	panels  []panel
	index   []byte
	wide    bool
	maxOnes int
}

func (p *Plan) Bytes() int    { return 2*len(p.panels) + len(p.index) }
func (p *Plan) WorkLen4() int { return 16 * len(p.panels) }
func (p *Plan) Panels() int   { return len(p.panels) }
func (p *Plan) Slots() (s int) {
	for _, part := range p.panels {
		s += int(part.slots)
	}
	return s
}

type path struct {
	bytes int64
	count int
	last  panel
}

// A width-16 interval has no spare selector. All rows must use exactly
// the same number of slots. Shorter intervals have a spare at index 15.
func partition(a []int8, m, k int, longest bool) []panel {
	if longest {
		return greedy(a, m, k)
	}
	b := int64(16) * int64((m+31)/32)
	best := make([]path, k+1)
	count := make([]uint8, m)
	for end := 1; end <= k; end++ {
		clear(count)
		for w := 1; w <= min(16, end); w++ {
			start := end - w
			lo, hi := uint8(16), uint8(0)
			for i, off := 0, start; i < m; i, off = i+1, off+k {
				count[i] += uint8(a[off])
				lo, hi = min(lo, count[i]), max(hi, count[i])
			}
			if w == 16 && lo != hi {
				continue
			}
			v := path{best[start].bytes + 66 + b*int64(hi), best[start].count + 1, panel{uint8(w), hi}}
			old := best[end]
			if w == 1 || v.bytes < old.bytes || v.bytes == old.bytes && v.count <= old.count {
				best[end] = v
			}
		}
	}
	parts := make([]panel, 0, best[k].count)
	for k > 0 {
		v := best[k].last
		parts = append(parts, v)
		k -= int(v.width)
	}
	slices.Reverse(parts)
	return parts
}

func greedy(a []int8, m, k int) []panel {
	var result []panel
	for j := 0; j < k; {
		w := min(16, k-j)
		lo, hi, short := 16, 0, 0
		for i := 0; i < m; i++ {
			row := a[i*k+j : i*k+j+w]
			n := 0
			for _, v := range row {
				n += int(v)
			}
			lo, hi = min(lo, n), max(hi, n)
			short = max(short, n-int(row[w-1]))
		}
		if w == 16 && lo != hi {
			w, hi = 15, short
		}
		result = append(result, panel{uint8(w), uint8(hi)})
		j += w
	}
	return result
}

// Pack reads row-major a once for validation. No part of a is retained.
// Bound the length of a row by the largest count of -128 terms whose
// sum is representable in int32. The narrower SIMD path checks maxOnes.
func Pack(a []int8, m, k int, strategy Strategy) (*Plan, error) {
	if m <= 0 || k <= 0 || k > 1<<24 || m > math.MaxInt/32 || m > len(a)/k || len(a) != m*k ||
		strategy > Bytes {
		return nil, ErrShape
	}
	p := &Plan{m: m, k: k, wide: strategy == Bytes}
	for i := range m {
		ones := 0
		for _, v := range a[i*k : (i+1)*k] {
			if uint8(v) > 1 {
				return nil, ErrShape
			}
			ones += int(v)
		}
		p.maxOnes = max(p.maxOnes, ones)
	}
	p.panels = partition(a, m, k, strategy == Longest)
	step := 16
	if p.wide {
		step = 32
	}
	stride := int64(step) * int64(p.Slots())
	blocks := int64((m + 31) / 32)
	if stride > (math.MaxInt-int64(2*len(p.panels)))/blocks {
		return nil, ErrShape
	}
	p.index = make([]byte, int(stride*blocks))
	pos := 0
	for base := 0; base < m; base += 32 {
		first := 0
		for _, part := range p.panels {
			width, slots := int(part.width), int(part.slots)
			for lane := 0; lane < min(32, m-base); lane++ {
				start := (base+lane)*k + first
				at := pos + lane%step
				shift := uint(4 * (lane / step))
				for j, v := range a[start : start+width] {
					if v != 0 {
						p.index[at] |= byte(j) << shift
						at += step
					}
				}
				// Only shorter panels can need padding. Their right table
				// always has a zero at 15, also for full-width byte indices.
				for ; at < pos+step*slots; at += step {
					p.index[at] |= 15 << shift
				}
			}
			first += width
			pos += step * slots
		}
	}
	return p, nil
}
