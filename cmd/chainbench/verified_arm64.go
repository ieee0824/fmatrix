//go:build chainbench && !purego

package main

import (
	"fmatrix/internal/indexpanel"
	"fmatrix/internal/method4"
)

func verifiedTrials(p *problem, dst []int32, cols []byte, dense func() method4.Plan, add func(string, method4.Plan, error), pack bool) []trial {
	m, k := p.m, p.k
	if k != 128 || len(cols) != 16*m {
		panic("expected 16 of 128")
	}
	must := func(q method4.Plan, err error) method4.Plan {
		if err != nil {
			panic(err)
		}
		return q
	}
	specs := []seriesPlan{
		{name: "slimdense", estimate: m*96 + (128 << 10), build: func() method4.Plan { return must(indexpanel.PackActiveDense(cols, m, k, 16)) }},
		{name: "degree3", estimate: m*16 + (128 << 10), build: func() method4.Plan { return must(indexpanel.PackDegree16(cols, m, k, 3)) }},
	}
	for i, name := range []string{"pair3", "fused3", "quick3", "quickbits3"} {
		specs = append(specs, seriesPlan{name: name, estimate: 4*m + (8 << 20), build: func() method4.Plan {
			var q *indexpanel.Projection
			var err error
			if i < 2 {
				q, err = indexpanel.PackProjection(cols, m, k, 16, 3, i%2 != 0)
			} else {
				q, _, err = indexpanel.PackVerifiedProjection(cols, m, k, 16, 3, i%2 != 0)
			}
			if err != nil {
				panic(err)
			}
			return q.Paired()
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
	add("dense", dense(), nil)
	q, err := indexpanel.DirectPositions16(cols, m, k, 16)
	add("direct16", q, err)
	for _, s := range specs {
		add(s.name, s.build(), nil)
	}
	return nil
}
