package main

import "fmatrix/factorgrid"

// Use dense indexing for the transpose oracle, independently of the plans.
func (s searchTrial) backward() []batch {
	var all []batch
	for _, n := range []int{1, 4} {
		p := batch{n: n, b: rhs(s.m, n), out: make([]int64, n*s.k), want: make([]int64, changes*n*s.k)}
		for a, c := range s.a {
			if c == 0 {
				continue
			}
			i, j := a/s.k, a%s.k
			for k := range changes {
				for h := range n {
					p.want[(k*s.k+j)*n+h] += int64(c) * p.b[(k*s.m+i)*n+h]
				}
			}
		}
		all = append(all, p)
	}
	return all
}

func (s searchTrial) reverse() {
	back := s.backward()
	_, best := mergeCompiled(s.sample, "tree")
	low := best.TransposeStats().Additions
	save := func(name string, p *factorgrid.MergeTree, budget uint64, a factorgrid.MergeDesign, r int) {
		add := s.verify(p)
		rev := p.TransposeStats().Additions
		check(add-s.best.adds == rev-low && rev <= low*r && uint64(add)*a.Den <= uint64(s.best.adds)*a.Num, s.name+" reverse bounds")
		for _, q := range back {
			q.method(s.name, plan{mul: p.MulTranspose, fixed: true, words: p.WorkLen()})
		}
		s.record(name, budget, a.Splits, a.Degrees, a.Num, a.Den, r, add, low, rev, s.best.muls, p.RetainedBytes(), 8*p.WorkLen())
	}
	p, z, e := factorgrid.CompileMergeTransposeBound(s.e, s.m, s.k, s.opt)
	die(e)
	check(z.Active == s.active, s.name+" fixed active")
	save("fixed", p, 0, factorgrid.MergeDesign{Num: uint64(max(1, z.Height)), Den: 1}, z.Cover)
	p, g, e := factorgrid.CompileMergeGrowth(s.e, s.m, s.k, 4, s.opt)
	die(e)
	h := factorgrid.MergeDesign{Active: s.active, Degrees: g.Degrees, Splits: g.Splits}
	h.Num, h.Den, e = factorgrid.MergeScheduleWorstRatio(s.active, h.Degrees)
	die(e)
	f, e := factorgrid.OptimizeMergeSchedule(s.active, g.Splits, 0)
	die(e)
	t, e := factorgrid.DesignMergeTranspose(s.active, g.Splits)
	die(e)
	b, e := factorgrid.DesignMergeTranspose(s.active, uint64(max(0, s.active-1)))
	die(e)
	for i, a := range []factorgrid.MergeDesign{b.MergeDesign, h, f.MergeDesign, t.MergeDesign} {
		name := []string{"binary", "growth", "forward", "reverse"}[i]
		q, y, e := factorgrid.CompileMergeSchedule(s.e, s.m, s.k, a.Degrees, factorgrid.MergeScheduleOptions{MergeSearchOptions: s.opt})
		die(e)
		r, e := factorgrid.MergeScheduleTransposeRatio(s.active, a.Degrees)
		die(e)
		check(a.Splits == y.Splits && a.Splits <= g.Splits && y.Active == s.active && t.Cover <= r &&
			(i != 3 || t.Cover == r) && (i != 1 || q.Stats().Additions == p.Stats().Additions), s.name+" schedule fit")
		budget := g.Splits
		if i == 0 {
			budget = b.Splits
		}
		save(name, q, budget, a, r)
	}
}

type reversiblePlan interface {
	Stats() factorgrid.Stats
	TransposeStats() factorgrid.Stats
	WorkLenFor(int) int
	RetainedBytes() uint64
	Mul([]int64, []int64, int, []int64) error
	MulTranspose([]int64, []int64, int, []int64) error
}

func (s searchTrial) encoding() {
	back := s.backward()
	_, base := mergeCompiled(s.sample, "tree")
	emit := func(name string, p reversiblePlan, refs, bits, reads, skips, runs, lo int, fallback bool) {
		v := p.Stats()
		check(v.Multiplies == s.best.muls && v.Additions == s.best.adds && p.TransposeStats().Additions == base.TransposeStats().Additions, s.name+" representation")
		for _, q := range s.runs {
			q.method(s.name, plan{mul: p.Mul, fixed: true, words: p.WorkLenFor(q.n)})
		}
		for _, q := range back {
			q.method(s.name, plan{mul: p.MulTranspose, fixed: true, words: p.WorkLenFor(q.n)})
		}
		s.record(name, v.Additions, v.Multiplies, v.IndexBytes, v.IndexBytes+8*v.Coefficients, p.RetainedBytes(), 8*p.WorkLenFor(1), 8*p.WorkLenFor(4), refs, bits, reads, skips, runs, lo, fallback)
	}
	var sizes [3]int
	for i, m := range []factorgrid.MergeTapeMode{factorgrid.MergeBinaryTape, factorgrid.MergeFoldTape, factorgrid.MergeRunTape} {
		t, e := base.Tape(m)
		die(e)
		a := t.Layout()
		sizes[i] = t.Stats().IndexBytes
		emit([]string{"binary", "fold", "runs"}[i], t, a.References, a.IndexBits, a.References, 0, a.Runs, 0, false)
	}
	w, z, e := base.ByteRunTape(0)
	die(e)
	check(z.IndexBytes == w.Stats().IndexBytes && z.IndexBytes >= z.LowerBound && z.IndexBytes-z.LowerBound <= 20 && z.LowerBound <= sizes[2], s.name+" arity certificate")
	emit("bytes", w, z.References, z.IndexBits, z.References, 0, z.Runs, z.LowerBound, false)
	r, e := base.Rings()
	die(e)
	b := r.Layout()
	emit("rings", r, b.References, b.IndexBits, b.References, 0, 0, 0, false)
	c, e := base.Carry()
	die(e)
	d := c.Layout()
	check(c.Stats().IndexBytes <= min(sizes[1], sizes[2]), s.name+" carry bytes")
	emit("carry", c, d.References, d.IndexBits, d.Reads, d.SkippedStores, d.Runs, 0, d.Fallback)
}
