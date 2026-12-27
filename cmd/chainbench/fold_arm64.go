//go:build chainbench && !purego

package main

import "fmatrix/internal/method4"

func foldTrials(p *problem, dst []int32) []trial {
	specs := make([]seriesPlan, 0, len(method4.FoldNames))
	for id, name := range method4.FoldNames {
		s := seriesPlan{name: name, estimate: 96*p.m + (512 << 10), build: func() method4.Plan {
			v, e := method4.PrepareFold(id, p.a, p.m, p.k)
			if e != nil {
				panic(e)
			}
			return v
		}}
		s.ready = s.build()
		s.work = make([]uint32, s.ready.WorkLen4()+1)
		specs = append(specs, s)
	}
	return setupSeriesTrials(p, dst, specs)
}
