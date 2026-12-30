package main

import (
	"fmatrix/factorgrid"
	"math/bits"
)

func (s searchTrial) components() {
	exact := s.best.adds
	for _, width := range []int{0, 2, 4, 8, 16, 32} {
		opt := s.opt
		opt.Checks = 1 << 40
		p, z, e := factorgrid.CompileMergeComponents(s.e, s.m, s.k, width, opt)
		die(e)
		v := p.Stats()
		check(z.Active == s.active && z.Additions == v.Additions && v.Multiplies == s.best.muls &&
			z.Leaves <= len(s.e) && z.Leaves >= z.Active, s.name+" components")
		if width == 0 {
			exact = v.Additions
			check(exact <= s.best.adds, s.name+" component optimum")
		}
		check(v.Additions >= exact && v.Additions <= exact*z.Factor, s.name+" component ratio")
		for _, q := range s.runs {
			q.method(s.name, plan{mul: p.Mul, fixed: true, words: p.WorkLen()})
		}
		s.record(width, z.Width, z.Count, z.Leaves, z.Widest, z.Pairs, z.Trivial, z.Factor, z.Splits, exact,
			v.Additions, v.Multiplies, p.RetainedBytes(), 8*p.WorkLen())
	}
}

func (s searchTrial) rounded() {
	opt := s.opt
	opt.Checks = 1 << 40
	for _, x := range [][2]int{{1, 1}, {1, 4}, {4, 1}, {4, 4}, {4, 16}, {16, 16}} {
		a, b := x[0], x[1]
		p, z, e := factorgrid.CompileMergeRounded(s.e, s.m, s.k, a, b, opt)
		die(e)
		add := s.verify(p)
		check(z.Active == s.active && add == z.Actual && z.Lower <= s.best.adds && z.SearchLower == z.Lower, s.name+" rounded bounds")
		price, limit := int64(add), int64(z.Lower)
		if !z.Dense {
			price *= int64(a)
			limit *= int64(a + 1)
		}
		for j := 1; j < bits.Len(uint(s.active)); j++ {
			price *= int64(b)
			limit *= int64(b + 1)
		}
		check(price <= limit, s.name+" rounding factor")
		s.record(a, b, z.CoreEntries, z.Dense, z.Checks, z.Lower, add, s.best.muls, p.RetainedBytes(), 8*p.WorkLen())
	}
}

func (s searchTrial) tapes() {
	_, base := mergeCompiled(s.sample, "tree")
	check(s.best.adds == base.Stats().Additions, s.name+" tree count")
	recordTape := func(name string, v factorgrid.Stats, keep uint64, word, wide int,
		mul func([]int64, []int64, int, []int64) error, z factorgrid.MergeTapeLayout, f factorgrid.MergeFirstLayout) {
		check(v.Additions == s.best.adds+z.Extra && v.Multiplies == s.best.muls &&
			z.Extra <= z.Upper && 3*z.Extra >= 2*z.Upper, s.name+" tape stats")
		for _, q := range s.runs {
			w := word
			if q.n == 4 {
				w = wide
			}
			q.method(name, plan{mul: mul, words: w, fixed: true})
		}
		s.record(name, v.Additions, v.Multiplies, v.IndexBytes+8*v.Coefficients, keep, 8*word, 8*wide,
			z.Named, z.References, z.Headers, z.IndexBits, z.Candidates, z.Edges, z.Extra, z.Upper,
			f.SharedProducts, f.Live, f.Peak, f.Leaves, f.Atoms, f.Reuses, f.Tail, f.AtomBytes, f.ReuseBytes, f.Actions)
	}
	recordTape("tree", base.Stats(), base.RetainedBytes(), base.WorkLen(), base.WorkLen(), base.Mul,
		factorgrid.MergeTapeLayout{}, factorgrid.MergeFirstLayout{})
	var fold factorgrid.MergeTapeLayout
	for i, name := range []string{"binary", "fold", "trim"} {
		p, e := base.Tape(factorgrid.MergeTapeMode(i))
		die(e)
		z := p.Layout()
		if name == "fold" {
			fold = z
		}
		if name == "trim" {
			check(z.Named+z.Extra == fold.Named && z.References == fold.References && z.Headers+z.Extra == fold.Headers, s.name+" trim")
		}
		recordTape(name, p.Stats(), p.RetainedBytes(), p.WorkLen(), p.WorkLenFor(4), p.Mul, z, factorgrid.MergeFirstLayout{})
	}
	p, e := base.FirstUse()
	die(e)
	f := p.Layout()
	check(f.Shared == fold.Named && f.Atoms+f.Reuses+f.Shared == fold.References && f.Live <= f.Shared+f.SharedProducts &&
		f.Peak-f.Live == min(1, f.Atoms) && p.WorkLen() == s.k+f.Live && p.DirectWorkLen() == f.Live, s.name+" first-use bound")
	z := factorgrid.MergeTapeLayout{Named: f.Shared, References: f.Atoms + f.Reuses - f.Tail - s.best.muls}
	recordTape("first", p.Stats(), p.RetainedBytes(), p.DirectWorkLen(), p.DirectWorkLen(), p.MulDirect, z, f)
}
