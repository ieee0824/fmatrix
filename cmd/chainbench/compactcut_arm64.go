//go:build chainbench && !purego

package main

import "fmatrix/internal/method4"

func compactCutTrials(p *problem, dst []int32, lists bool) []trial {
	names, prepare := method4.CompactCutNames[:], method4.PrepareCompactCut
	if lists {
		names, prepare = method4.ListCutNames[:], method4.PrepareListCut
	}
	specs := make([]seriesPlan, 0, len(names))
	for id, name := range names {
		s := seriesPlan{name: name, estimate: (640 << 10) + p.m*128, build: func() method4.Plan {
			v, err := prepare(id, p.a, p.m, p.k)
			if err != nil {
				panic(err)
			}
			return v
		}}
		s.ready = s.build()
		s.work = make([]uint32, s.ready.WorkLen4()+1)
		specs = append(specs, s)
	}
	return setupSeriesTrials(p, dst, specs)
}
