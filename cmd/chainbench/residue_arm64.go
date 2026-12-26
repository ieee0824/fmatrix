//go:build chainbench && !purego

package main

import (
	"fmatrix/internal/indexpanel"
	"fmatrix/internal/method4"
)

func residueTrials(p *problem, dst []int32, cols []byte, dense func() method4.Plan, add func(string, method4.Plan, error), pack bool) []trial {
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
	for _, name := range []string{"rewrite", "repair", "repairbits", "writevec", "vector", "vecbits", "residual", "resvec", "resbits"} {
		accelerated := name == "writevec" || name == "vector" || name == "vecbits" || name == "resvec" || name == "resbits"
		// A change of kernel alone reuses the packed left matrix.
		if pack && accelerated && name != "resbits" {
			continue
		}
		o := indexpanel.RepairOptions{
			Groups: 3, Windows: 8, RowsPerWindow: 64, MaxExceptions: m / 4,
			Rewrite:  name == "rewrite" || name == "writevec",
			Compact:  name == "repairbits" || name == "vecbits" || name == "resbits",
			Residual: name == "residual" || name == "resvec" || name == "resbits",
		}
		estimate := m*64 + (256 << 10)
		if o.Residual {
			estimate = m*128 + (512 << 10)
		}
		specs = append(specs, seriesPlan{name: name, estimate: estimate, build: func() method4.Plan {
			if q, ok := indexpanel.TryRepairProjection(cols, m, k, 16, o); ok {
				if accelerated {
					return q.Accelerated()
				}
				return q
			}
			return must(indexpanel.PackDegree16(cols, m, k, 3))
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
