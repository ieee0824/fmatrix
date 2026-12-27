//go:build chainbench && !purego

package main

import (
	"fmatrix/internal/indexpanel"
	"fmatrix/internal/method4"
)

func suffixTrials(p *problem, dst []int32, add func(string, method4.Plan, error), pack bool) []trial {
	m, k := p.m, p.k
	must := func(q method4.Plan, err error) method4.Plan {
		if err != nil {
			panic(err)
		}
		return q
	}
	estimate := 64*m + (8 << 10)
	specs := []seriesPlan{{name: "slots", estimate: estimate, build: func() method4.Plan {
		return must(indexpanel.PackCodeSlots(p.a, m, k))
	}}}
	for _, s := range []struct {
		name   string
		mode   indexpanel.CodeMode
		repair int
	}{
		{"wide5", indexpanel.CodeWide, -1},
		{"side16", indexpanel.Code16Side, -1},
		{"byte24", indexpanel.Code24, -1},
		{"nine16", indexpanel.Code16Side, 0},
		{"nine24", indexpanel.Code24, 0},
		{"add16", indexpanel.Code16Side, 1},
		{"add24", indexpanel.Code24, 1},
		{"gap16", indexpanel.Code16Side, 2},
		{"gap24", indexpanel.Code24, 2},
		{"all16", indexpanel.Code16Side, 3},
		{"all24", indexpanel.Code24, 3},
	} {
		specs = append(specs, seriesPlan{name: s.name, estimate: estimate, build: func() method4.Plan {
			if s.repair < 0 {
				return must(indexpanel.PackCode16(p.a, m, k, s.mode, m/4))
			}
			limit := m / 4
			if s.repair == 3 {
				limit = m
			}
			return must(indexpanel.PackSuffix(p.a, m, k, s.mode, indexpanel.SuffixMode(min(s.repair, 2)), limit))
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
