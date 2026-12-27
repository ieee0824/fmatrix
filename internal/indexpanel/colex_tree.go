//go:build !armprobe || colexprobe

package indexpanel

import "math/bits"

// The star and the minimum-radius tree share column 0 as centre and
// initial set {0,...,a-1}. In the latter tree each red i=1..a-1 has
// blue leaf i+a-1. The remaining blue vertices are direct leaves.
func (p *ColexPlan) parent(mask uint32) (from, to int) {
	arms := uint32(1)<<p.a - 2
	blue := mask &^ (arms | 1)
	joint := uint32(0)
	if p.mode == ColexTree {
		joint = blue >> (p.a - 1) & arms
		if z := joint &^ mask; z != 0 {
			// Move an outer token back to its own vacant red vertex.
			v := bits.TrailingZeros32(z)
			return v + p.a - 1, v
		}
		blue &^= arms << (p.a - 1)
	}
	if mask&1 == 0 {
		// The centre is missing. There is a surplus at a direct
		// leaf or in a complete arm.
		return bits.TrailingZeros32(blue | joint), 0
	}
	// An empty arm accepts the centre token.
	return 0, bits.TrailingZeros32(arms &^ (mask | joint))
}

func (p *ColexPlan) depth(mask uint32) int {
	joint := uint32(0)
	arms := uint32(1)<<p.a - 2
	if p.mode == ColexTree {
		joint = mask >> (p.a - 1) & arms
	}
	// One cut for every selected blue leaf and another for a red
	// branch with both or neither endpoint selected.
	return bits.OnesCount32(mask>>p.a) + bits.OnesCount32(arms&^(mask^joint))
}

func colexRank(mask uint32, binom *[colexLimit][colexLimit/2 + 1]int) int {
	r := 0
	for i := 1; mask != 0; i++ {
		r += binom[bits.TrailingZeros32(mask)][i]
		mask &= mask - 1
	}
	return r
}

func (p *ColexPlan) tree() {
	var start [colexLimit]int
	var binom [colexLimit][colexLimit/2 + 1]int
	for i := range p.n {
		for k := 0; k <= p.a; k++ {
			binom[i][k] = colexBinomial(i, k)
		}
	}
	seed := uint32(1)<<p.a - 1
	x := seed
	for i := 1; i < p.m; i++ {
		x = colexNext(x)
		start[p.depth(x)]++
	}
	off := 0
	for i, v := range start {
		start[i], off = off, off+v
	}
	p.ops = make([]colexOp, p.m-1)
	p.diffs = make([]uint16, 0, p.n+p.a-2)
	var ids [colexLimit * colexLimit]byte
	x = seed
	for i := 1; i < p.m; i++ {
		x = colexNext(x)
		d := p.depth(x)
		u, v := p.parent(x)
		pred := x ^ (1<<u | 1<<v)
		idx := colexRank(pred, &binom)
		key := colexLimit*u + v
		if ids[key] == 0 {
			p.diffs = append(p.diffs, uint16(u<<5|v))
			ids[key] = byte(len(p.diffs))
		}
		p.ops[start[d]] = colexOp{uint32(idx), uint32(i<<10) | uint32(ids[key]-1)}
		start[d]++
	}
}
