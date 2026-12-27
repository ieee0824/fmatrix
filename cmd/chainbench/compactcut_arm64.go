//go:build chainbench && !purego

package main

import "fmatrix/internal/method4"

func compactCutTrials(p *problem, dst []int32) []trial {
	specs := make([]seriesPlan, 0, len(method4.CompactCutNames))
	for id, name := range method4.CompactCutNames {
		s := seriesPlan{name: name, estimate: (640 << 10) + p.m*128, build: func() method4.Plan {
			v, err := method4.PrepareCompactCut(id, p.a, p.m, p.k)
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
