//go:build chainbench && !purego

package main

import (
	"fmatrix/internal/indexpanel"
	"fmatrix/internal/method4"
)

func holeTrials(p *problem, dst []int32, cols []byte, dense func() method4.Plan, add func(string, method4.Plan, error), pack bool) []trial {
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
	base := m*16 + (128 << 10)
	specs := []seriesPlan{
		{name: "shape4", estimate: base, build: func() method4.Plan { return must(indexpanel.PackShapes(cols, m, k, 16)) }},
		{name: "slimdense", estimate: m*64 + (128 << 10), build: func() method4.Plan { return must(indexpanel.PackActiveDense(cols, m, k, 16)) }},
		{name: "skip", estimate: base, build: func() method4.Plan { return must(indexpanel.PackSkips(cols, m, k)) }},
	}
	for i, name := range []string{"short2", "short3", "short4"} {
		specs = append(specs, seriesPlan{name: name, estimate: base, build: func() method4.Plan { return must(indexpanel.PackShortMask(cols, m, k, i+2)) }})
	}
	specs = append(specs, seriesPlan{name: "unique", estimate: 128*m + (256 << 10), build: func() method4.Plan {
		return must(indexpanel.PackUniqueHoles(cols, m, k))
	}})
	for i, name := range []string{"all8", "hole8", "all6", "hole6"} {
		if pack && i >= 2 {
			break
		}
		specs = append(specs, seriesPlan{name: name, estimate: base, build: func() method4.Plan {
			q, err := indexpanel.PackHoles(cols, m, k, i%2 == 0)
			if err != nil {
				panic(err)
			}
			if i >= 2 {
				return q.Digits()
			}
			return q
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
