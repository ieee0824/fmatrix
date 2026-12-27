//go:build chainbench && !purego

package main

import "fmatrix/internal/method4"

func tailTrials(p *problem, dst []int32, add func(string, method4.Plan, error), pack bool) []trial {
	var specs []seriesPlan
	for id, name := range method4.TailNames {
		estimate := 8*p.m*p.k + (64 << 10)
		if id == 0 {
			estimate = denseBindingEstimate(p, estimate)
		}
		if id >= 2 {
			estimate = 128*p.m + (128 << 10)
		}
		if id >= 5 && id <= 6 {
			// Bound the setup batch independently of product scratch.
			estimate = 96*p.m + (512 << 10)
		}
		if id >= 7 {
			estimate = 160*p.m + (128 << 10)
		}
		if id >= 9 {
			estimate = 256*p.m + (1 << 20)
		}
		specs = append(specs, seriesPlan{name: name, estimate: estimate, build: func() method4.Plan {
			v, e := method4.PrepareTail(id, p.a, p.m, p.k)
			if e != nil {
				panic(e)
			}
			return v
		}})
	}
	if pack {
		for i := range specs {
			s := &specs[i]
			s.ready = s.build()
			s.work = make([]uint32, s.ready.WorkLen4()+1)
		}
		return setupSeriesTrials(p, dst, specs)
	}
	for _, s := range specs {
		add(s.name, s.build(), nil)
	}
	return nil
}
