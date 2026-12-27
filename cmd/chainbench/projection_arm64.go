//go:build chainbench && !purego

package main

import (
	"fmatrix/internal/indexpanel"
	"fmatrix/internal/method4"
)

// All methods take exactly the same sorted positions, including those
// that have to discover the set of live columns or linear relations.
func projectionTrials(p *problem, dst []int32, cols []byte, dense func() method4.Plan, add func(string, method4.Plan, error), pack bool) []trial {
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
		// Up to 40 active columns, plus the padded copy.
		{name: "slimdense", estimate: m*96 + (128 << 10), build: func() method4.Plan { return must(indexpanel.PackActiveDense(cols, m, k, 16)) }},
	}
	for i, name := range []string{"degree3", "degree4", "degree5"} {
		specs = append(specs, seriesPlan{name: name, estimate: base, build: func() method4.Plan { return must(indexpanel.PackDegree16(cols, m, k, i+3)) }})
	}
	for i, name := range []string{"coeff2", "coeff3", "coeff4", "coeff5", "tight2", "tight3", "tight4", "tight5", "pair3", "pair4", "pair5", "fused3", "fused4", "fused5"} {
		if i >= 8 && pack {
			break
		}
		g := int(name[len(name)-1] - '0')
		compact := i >= 4 && i < 8 || i >= 11
		specs = append(specs, seriesPlan{name: name, estimate: 4*m + (8 << 20), build: func() method4.Plan {
			q, err := indexpanel.PackProjection(cols, m, k, 16, g, compact)
			if err != nil {
				panic(err)
			}
			if i >= 8 {
				return q.Paired()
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
