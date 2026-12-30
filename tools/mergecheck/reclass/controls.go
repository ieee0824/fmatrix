package main

import (
	"fmt"
	"math/bits"
	"slices"

	"fmatrix/factorgrid"
)

// Test fixtures are deliberately small. The absolute sum of all terms
// in one cell is at most 2^49; even a difference stays in int64 range.
// This guard makes equality over the integers the tested property.
func dense(a, b matrix) (matrix, error) {
	if a.c != b.r || a.c > 128 {
		return matrix{}, fmt.Errorf("incompatible or large inner dimension")
	}
	for _, x := range []matrix{a, b} {
		if min(x.r, x.c) < 1 || max(x.r, x.c) > 512 || len(x.v) != x.r*x.c {
			return matrix{}, fmt.Errorf("invalid shape")
		}
		for _, v := range x.v {
			if v < -(1<<21) || v > 1<<21 {
				return matrix{}, fmt.Errorf("outside exact arithmetic envelope")
			}
		}
	}
	return makeMatrix(a.r, b.c, func(i, j int) int64 {
		var s int64
		for k := range a.c {
			s += a.at(i, k) * b.at(k, j)
		}
		return s
	}), nil
}

func oneSide(a, b, want matrix) (int, error) {
	p, err := factorgrid.CompileMerge(a.v, a.r, a.c, factorgrid.MergeOptions{Mode: factorgrid.MergeBalanced})
	if err != nil {
		return 0, err
	}
	out := make([]int64, len(want.v))
	if err = p.Mul(out, b.v, b.c, make([]int64, p.WorkLen())); err != nil {
		return 0, err
	}
	if !slices.Equal(out, want.v) {
		return 0, fmt.Errorf("one-sided merge disagrees with dense")
	}
	s := p.Stats()
	return (s.Multiplies + s.Additions) * b.c, nil
}

type controls struct {
	base, defaultPrep, defaultRun int
	lookupPrep, lookupRun         int
}

// Evaluate two strong controls for a binary right input with offset 0
// or 1. Separate work depending only on A and that alphabet from the
// application to this B. Counts exclude packing, comparisons and copies.
func binaryControls(a, b, want matrix) (controls, error) {
	z := controls{-1, -1, -1, -1, -1}
	base := int64(0)
	if slices.Max(b.v) == 2 {
		base = 1
	}
	for _, x := range b.v {
		if x != base && x != base+1 {
			return z, nil
		}
	}
	m, d, w := a.r, a.c, b.c
	z.base, z.defaultPrep, z.defaultRun = int(base), 0, 0
	out := make([]int64, len(want.v))
	for i := range m {
		row := out[i*w : (i+1)*w]
		if base != 0 {
			total := a.at(i, 0)
			for k := 1; k < d; k++ {
				total += a.at(i, k)
				z.defaultPrep++
			}
			for j := range row {
				row[j] = total
			}
		}
		for k := range d {
			c := a.at(i, k)
			if c != 0 {
				for j, x := range b.v[k*w : (k+1)*w] {
					if x != base {
						row[j] += c
						z.defaultRun++
					}
				}
			}
		}
	}
	if !slices.Equal(out, want.v) {
		return z, fmt.Errorf("default plus sparse differences disagrees with dense")
	}
	if d%8 != 0 {
		return z, nil
	}

	// All 256 masks, regardless of the generator's allowed popcounts.
	// Here one table is streamed at a time. To amortize its creation
	// across calls, retain m*(d/8)*256 words.
	z.lookupPrep, z.lookupRun = 0, 0
	masks := make([]byte, d/8*w)
	for k := range d {
		for j, x := range b.v[k*w : (k+1)*w] {
			if x != base {
				masks[(k/8)*w+j] |= 1 << (k & 7)
			}
		}
	}
	for i := range m {
		for g := range d / 8 {
			var table [256]int64
			if base != 0 {
				table[0] = a.at(i, 8*g)
				for k := 1; k < 8; k++ {
					table[0] += a.at(i, 8*g+k)
					z.lookupPrep++
				}
			}
			for x := 1; x < 256; x++ {
				y, c := x&(x-1), a.at(i, 8*g+bits.TrailingZeros(uint(x)))
				if base == 0 && y == 0 {
					table[x] = c
				} else {
					table[x] = table[y] + c
					z.lookupPrep++
				}
			}
			for j, mask := range masks[g*w : (g+1)*w] {
				if g == 0 {
					out[i*w+j] = table[mask]
				} else {
					out[i*w+j] += table[mask]
					z.lookupRun++
				}
			}
		}
	}
	if !slices.Equal(out, want.v) {
		return z, fmt.Errorf("8-bit lookup disagrees with dense")
	}
	return z, nil
}

type result struct {
	audit
	controls
	raw, image, rawBest, best, rawPaid, paid uint64
	cells, cuts                              int
	extra                                    uint64
}

func compare(a, b, want matrix, probes bool) (result, error) {
	root, proof := oracle(a, b, probes)
	z := result{audit: proof}
	if !slices.Equal(root.y.v, want.v) {
		return z, fmt.Errorf("interval product disagrees with dense")
	}
	p, err := factorgrid.CompileMergeTwoSide(a.v, a.r, a.c, factorgrid.MergeBalanced)
	if err != nil {
		return z, err
	}
	out := make([]int64, len(want.v))
	var stats [4]factorgrid.MergeTwoSideStats
	for i, opt := range []factorgrid.MergeTwoSideOptions{
		{Raw: true, Full: true}, {Full: true}, {Raw: true}, {},
	} {
		// Poison every destination, including cells that should be zero.
		for j, v := range want.v {
			out[j] = ^v
		}
		s, e := p.Evaluate(out, b.v, b.c, opt)
		if e != nil {
			return z, fmt.Errorf("options %+v: %w", opt, e)
		}
		price := root.cut[i&1]
		if opt.Full {
			price = root.full[i&1]
		}
		if !slices.Equal(out, want.v) || s.SelectedOperations() != price ||
			s.Operations() > 2*price || s.Products+s.TableAdds > price {
			return z, fmt.Errorf("options %+v disagree with dense or cost oracle: %+v, oracle %d", opt, s, price)
		}
		stats[i] = s
	}
	z.raw, z.image = stats[0].Operations(), stats[1].Operations()
	z.rawBest, z.best = stats[2].SelectedOperations(), stats[3].SelectedOperations()
	z.rawPaid, z.paid = stats[2].Operations(), stats[3].Operations()
	z.cells, z.cuts, z.extra = stats[3].Cells, stats[3].Cuts, stats[3].DiscardedAdds
	if (z.saved == 0) != (z.raw == z.image) || z.image > z.raw || z.best > z.rawBest {
		return z, fmt.Errorf("invalid class reduction %+v", z)
	}
	z.controls, err = binaryControls(a, b, want)
	return z, err
}
