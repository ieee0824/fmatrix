package main

func (s searchTrial) runTapes() {
	_, p := mergeCompiled(s.sample, "tree")
	var score [6]int64
	for _, limit := range []int{2, 4, 0} {
		prev := s.m + 1
		for i, price := range []int{0, 1, 2, 4, 8, 32} {
			q, z, e := p.RunTape(limit, price)
			die(e)
			g, v := q.Layout(), q.Stats()
			check(g.Named+z.Expanded == s.best.adds && g.References+z.Expanded+z.Skipped == 2*s.best.adds+s.m &&
				g.Runs == z.Runs && prev >= z.Runs && (limit == 2 || score[i] >= z.Cost) &&
				z.Cost == int64(g.References+price*z.Runs) &&
				z.Trials <= s.best.adds+2*s.m && v.Multiplies == s.best.muls && v.Additions == s.best.adds, s.name+" run counts")
			score[i] = z.Cost
			prev = z.Runs
			for _, b := range s.runs {
				b.method("runs", plan{mul: q.Mul, fixed: true, words: q.WorkLenFor(b.n)})
			}
			s.record(limit, price, z.Runs, z.Widest, z.Expanded, z.Skipped, z.Trials, z.Cost,
				g.References, g.IndexBits, v.IndexBytes+8*v.Coefficients, q.RetainedBytes(), 8*q.WorkLen(), 8*q.WorkLenFor(4))
		}
	}
}

func (s searchTrial) stages() {
	_, p := mergeCompiled(s.sample, "tree")
	var score [5]int64
	for _, limit := range []int{3, 4, 0} {
		prev := s.best.adds + 1
		for i, price := range []int{0, 1, 3, 6, 12} {
			q, z, e := p.StageTape(limit, price, 4)
			die(e)
			g, v := q.Layout(), q.Stats()
			a := z.Outputs
			check(g.Named+z.Expanded+a.Expanded == s.best.adds &&
				g.References+z.Expanded+a.Expanded+a.Skipped == 2*s.best.adds+s.m &&
				g.Runs == a.Runs && prev >= z.Groups && (limit == 3 || score[i] >= z.Cost) &&
				z.Cost == int64(g.References+price*z.Groups+4*a.Runs) && z.Cost <= a.Cost &&
				a.Trials+z.Trials <= s.best.adds+2*s.m && v.Multiplies == s.best.muls && v.Additions == s.best.adds, s.name+" stage counts")
			score[i] = z.Cost
			prev = z.Groups
			for _, b := range s.runs {
				b.method("stages", plan{mul: q.Mul, fixed: true, words: q.WorkLenFor(b.n)})
			}
			s.record(limit, price, 4, z.Groups, z.Widest, z.Expanded, z.Trials, a.Runs, a.Expanded, a.Trials,
				a.Cost, z.Cost, g.References, g.IndexBits, v.IndexBytes+8*v.Coefficients, q.RetainedBytes(), 8*q.WorkLen(), 8*q.WorkLenFor(4))
		}
	}
}
