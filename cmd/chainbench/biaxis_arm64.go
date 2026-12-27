//go:build chainbench && !purego

package main

import (
	"fmatrix/internal/indexpanel"
	"fmatrix/internal/method4"
)

func biaxisTrials(p *problem, dst []int32, add func(string, method4.Plan, error), pack, guards bool) []trial {
	var specs []seriesPlan
	if guards {
		names := []string{"single-plain", "single-word", "single-rect", "single-both", "dual-plain", "dual-word", "dual-rect", "dual-both"}
		for id, name := range names {
			specs = append(specs, seriesPlan{name: name, estimate: 896*p.m + (1 << 20), build: func() method4.Plan {
				v, e := indexpanel.PackGuarded(p.a, p.m, p.k, id < 4, indexpanel.DualGuard(id%4))
				if e != nil {
					panic(e)
				}
				return v
			}})
		}
	} else {
		for id, name := range method4.BiaxisNames {
			estimate := 896*p.m + (1 << 20)
			if id <= 1 {
				estimate = 8*p.m*p.k + (64 << 10)
			}
			if id == 0 {
				estimate = denseBindingEstimate(p, estimate)
			}
			if id == 2 {
				estimate = 128*p.m + (128 << 10)
			}
			specs = append(specs, seriesPlan{name: name, estimate: estimate, build: func() method4.Plan {
				z, e := method4.PrepareBiaxis(id, p.a, p.m, p.k)
				if e != nil {
					panic(e)
				}
				return z
			}})
		}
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
