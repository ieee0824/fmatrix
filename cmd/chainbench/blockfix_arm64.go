//go:build chainbench && !purego

package main

import (
	"fmatrix/internal/indexpanel"
	"fmatrix/internal/method4"
)

func blockfixTrials(p *problem, dst []int32, add func(string, method4.Plan, error), pack bool) []trial {
	m, k := p.m, p.k
	must := func(q method4.Plan, err error) method4.Plan {
		if err != nil {
			panic(err)
		}
		return q
	}
	estimate := 64*m + (8 << 10)
	var specs []seriesPlan
	names := []string{"slots", "wide5", "nine16", "nine24", "gap16", "gap24",
		"late16", "t256-16", "t512-16", "t2048-16", "late24", "t256-24", "t512-24", "t2048-24"}
	for id, name := range names {
		specs = append(specs, seriesPlan{name: name, estimate: estimate, build: func() method4.Plan {
			switch id {
			case 0:
				return must(indexpanel.PackCodeSlots(p.a, m, k))
			case 1:
				return must(indexpanel.PackCode16(p.a, m, k, indexpanel.CodeWide, m/4))
			case 2, 3, 4, 5:
				mode := [2]indexpanel.CodeMode{indexpanel.Code16Side, indexpanel.Code24}[id&1]
				op := [2]indexpanel.SuffixMode{indexpanel.ReplaceFive, indexpanel.GapThree}[(id-2)/2]
				return must(indexpanel.PackSuffix(p.a, m, k, mode, op, m/4))
			default:
				mode := [2]indexpanel.CodeMode{indexpanel.Code16Side, indexpanel.Code24}[(id-6)/4]
				blocks := [4]int{0, 1, 2, 8}[(id-6)%4]
				return must(indexpanel.PackLocalPatch(p.a, m, k, mode, blocks, m/4))
			}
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
