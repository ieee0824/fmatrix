//go:build chainbench && !purego

package main

import (
	"fmatrix/internal/indexpanel"
	"fmatrix/internal/method4"
)

func jointTrials(p *problem, dst []int32, cols []byte, dense func() method4.Plan, add func(string, method4.Plan, error), pack bool) []trial {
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
	direct := func() method4.Plan { return must(indexpanel.DirectPositions16(cols, m, k, 16)) }
	specs := []seriesPlan{
		{name: "dense", build: dense, estimate: 3 * m * k},
		{name: "direct16", build: direct, estimate: 16 * m},
		{name: "quota5", build: func() method4.Plan { return must(indexpanel.PackQuota(cols, m, k, 16, 5)) }, estimate: 16*m + (128 << 10)},
		{name: "quota6", build: func() method4.Plan { return must(indexpanel.PackQuota(cols, m, k, 16, 6)) }, estimate: 16*m + (128 << 10)},
		{name: "local6", build: func() method4.Plan { return must(indexpanel.PackQuotaVector(cols, m, k, 16)) }, estimate: 16*m + (128 << 10)},
		{name: "circle", build: func() method4.Plan { return must(indexpanel.PackCircle(cols, m, k, 16, true)) }, estimate: 16*m + (128 << 10)},
		{name: "match-one", build: func() method4.Plan { return must(indexpanel.PackMatched(cols, m, k, 16, indexpanel.MatchSingle)) }, estimate: 16*m + (128 << 10)},
	}
	for _, name := range []string{"natural", "separate", "joint", "twobias", "holes", "scalar", "ring", "full", "limited"} {
		opts := indexpanel.JointOptions{Natural: name == "natural", Separate: name == "separate" || name == "twobias",
			Missing: name != "natural" && name != "separate" && name != "joint", Scalar: name == "scalar", Ring: name == "ring", MaxPatches: m / 4}
		if name == "full" {
			opts.Sample = m
		}
		if name == "limited" {
			opts.Sample = 512
		}
		specs = append(specs, seriesPlan{name: name, estimate: 64*m + (1 << 20), build: func() method4.Plan {
			if q, ok := indexpanel.TryJoint(cols, m, k, 16, opts); ok {
				return q
			}
			return direct()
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
	for _, spec := range specs {
		add(spec.name, spec.build(), nil)
	}
	return nil
}
