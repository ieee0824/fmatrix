//go:build !armprobe || groupprobe

package indexpanel

import (
	"math"
	"unsafe"
)

// Product consumes the caller's original B every time. The three buffers
// must be disjoint. WorkLen4 counts uint32 words.
type Product interface {
	Bytes() int
	WorkLen4() int
	Mul4(dst []int32, b []int8, work []uint32) error
}

// Alternatives is for side-by-side measurement. A caller only needs to
// retain its chosen Product. Metadata and the other plans can be dropped.
type Alternatives struct {
	Plain4, Plain8          *Plan
	Group4, Group8, Smaller Product
	Direct                  *Direct8
	Rank, Classes, Largest  int
	Balanced, Changed       bool
}

func total(p Product) int64 { return int64(p.Bytes()) + 4*int64(p.WorkLen4()) }

// CompareColumns is restricted to binary inputs of constant row degree,
// k <= 256. It only reorders columns if the packed representation,
// including its correspondence table and scratch, is strictly smaller.
func CompareColumns(a []int8, m, k int) (Alternatives, error) {
	var r Alternatives
	if k < 1 || k > 256 || m <= 0 || m > math.MaxInt/32 || m > len(a)/k || m*k != len(a) {
		return r, ErrShape
	}
	d, err := PackDirect(a, m, k)
	if err != nil {
		return r, err
	}
	p, err := Pack(a, m, k, Minimum)
	if err != nil || len(p.index) > (math.MaxInt-2*p.Panels())/2 {
		return r, ErrShape
	}
	r.Direct, r.Plain4, r.Plain8 = d, p, expand(p)
	r.Group4, r.Group8 = r.Plain4, r.Plain8
	g, rank, ok := recoverGroups(a, m, k)
	r.Rank, r.Classes, r.Balanced = rank, len(g), ok
	for _, part := range g {
		r.Largest = max(r.Largest, len(part.columns))
	}
	if ok && r.Largest <= 16 {
		bins := arrange(g)
		cost := int64(66*len(bins)+5*k) + int64((m+31)/32)*16*int64(d.degree)
		if cost < total(p) {
			x := encodeGroups(a, m, k, d.degree, bins)
			r.Group4 = x
			r.Group8 = &reordered{expand(x.p), x.order}
			r.Changed = true
		}
	}
	r.Smaller = r.Group4
	if total(d) < total(r.Group4) {
		r.Smaller = d
	}
	return r, nil
}

// First fit by decreasing size. The result is optimal whenever we use
// ceil(k/16) panels, in particular for classes of size 16. No optimality
// is assumed for other packings.
func arrange(g []atom) []atom {
	var bins []atom
	for size := 16; size > 0; size-- {
		for _, part := range g {
			if len(part.columns) != size {
				continue
			}
			i := 0
			for i < len(bins) && len(bins[i].columns)+size > 16 {
				i++
			}
			if i == len(bins) {
				bins = append(bins, atom{})
			}
			bins[i].columns = append(bins[i].columns, part.columns...)
			bins[i].ones += part.ones
		}
	}
	return bins
}

// All rows have the exact slot count in each group. Write the packed
// indices directly, without an m*k copy of the permuted left operand.
func encodeGroups(a []int8, m, k, degree int, bins []atom) *reordered {
	p := &Plan{m: m, k: k, maxOnes: degree, panels: make([]panel, len(bins)),
		index: make([]byte, ((m+31)/32)*16*degree)}
	order := make([]byte, 0, k)
	for n, b := range bins {
		order = append(order, b.columns...)
		p.panels[n] = panel{uint8(len(b.columns)), uint8(b.ones)}
	}
	for i := range m {
		at := i/32*16*degree + i%16
		shift := uint(i % 32 / 16 * 4)
		row := a[i*k : (i+1)*k]
		for _, b := range bins {
			for j, c := range b.columns {
				if row[c] != 0 {
					p.index[at] |= byte(j) << shift
					at += 16
				}
			}
		}
	}
	return &reordered{p, order}
}

// An eight-bit control with identical cuts, slot order and right tables.
func expand(p *Plan) *Plan {
	v := *p
	v.wide = true
	v.index = make([]byte, 2*len(p.index))
	for i, x := range p.index {
		j := 32*(i/16) + i%16
		v.index[j], v.index[j+16] = x&15, x>>4
	}
	return &v
}

type reordered struct {
	p     *Plan
	order []byte
}

func (r *reordered) Bytes() int    { return r.p.Bytes() + len(r.order) }
func (r *reordered) WorkLen4() int { return r.p.WorkLen4() + len(r.order) }

func (r *reordered) Mul4(dst []int32, b []int8, work []uint32) error {
	if r == nil || r.p == nil || len(dst) != 4*r.p.m || len(b) != 4*r.p.k || len(work) < r.WorkLen4() {
		return ErrShape
	}
	right := unsafe.Slice((*int8)(unsafe.Pointer(&work[0])), len(b))
	for j, c := range r.order {
		i := 4 * int(c)
		copy(right[4*j:4*j+4], b[i:i+4])
	}
	return r.p.Mul4(dst, right, work[len(r.order):])
}
