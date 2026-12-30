package main

import "fmatrix/factorgrid"

// The tree, its products and the interpreter stay fixed. Only the
// number of terms in each output run can vary. Compare record size
// and record plus simultaneous scratch, at both execution widths.
func (s searchTrial) footprint() {
	back := s.backward()
	_, base := mergeCompiled(s.sample, "tree")
	low := base.TransposeStats().Additions
	for _, limit := range []int{2, 4, 0} {
		save := func(p *factorgrid.MergeTape, name string, lower uint64, states int) [2]uint64 {
			a, v := p.Layout(), p.Stats()
			check(v.Multiplies == s.best.muls && v.Additions == s.best.adds && p.TransposeStats().Additions == low, s.name+" footprint arithmetic")
			for _, q := range s.runs {
				q.method(s.name, plan{mul: p.Mul, fixed: true, words: p.WorkLenFor(q.n)})
			}
			for _, q := range back {
				q.method(s.name, plan{mul: p.MulTranspose, fixed: true, words: p.WorkLenFor(q.n)})
			}
			size := p.RetainedBytes()
			w1, w4 := uint64(8*p.WorkLenFor(1)), uint64(8*p.WorkLenFor(4))
			s.record(limit, name, a.References, a.Runs, a.IndexBits, v.IndexBytes, v.IndexBytes+8*v.Coefficients,
				size, w1, w4, size+w1, size+w4, lower, states)
			return [2]uint64{size + w1, size + w4}
		}
		var trials [4][2]uint64
		b, _, e := base.ByteRunTape(limit)
		die(e)
		trials[0] = save(b, "bytes", 0, 0)
		r, _, e := base.RunTape(limit, 4)
		die(e)
		trials[1] = save(r, "runs", 0, 0)
		for k, width := range []int{1, 4} {
			p, z, e := base.FootprintTapeFor(limit, width)
			die(e)
			trials[k+2] = save(p, []string{"one", "four"}[k], z.LowerBound, z.BudgetStates)
			check(z.Exact() && z.TotalBytes == trials[k+2][k] && z.WorkWords == p.WorkLenFor(width), s.name+" footprint optimum")
		}
		for _, t := range trials {
			check(t[0] >= trials[2][0] && t[1] >= trials[3][1], s.name+" footprint dominance")
		}
	}
}
