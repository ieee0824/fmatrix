//go:build chainbench && !purego

package main

import (
	"fmatrix/internal/indexpanel"
	"fmatrix/internal/method4"
)

func emitTrials(p *problem, dst []int32, cols []byte, dense func() method4.Plan, add func(string, method4.Plan, error), pack bool) []trial {
	m, k := p.m, p.k
	if k != 128 || len(cols) != 16*m {
		panic("expected 16 of 128")
	}
	must := func(q indexpanel.Product, err error) indexpanel.Product {
		if err != nil {
			panic(err)
		}
		return q
	}
	base := 16*m + (128 << 10)
	specs := []seriesPlan{
		{name: "slimdense", estimate: m*64 + (128 << 10), build: func() method4.Plan { return must(indexpanel.PackActiveDense(cols, m, k, 16)) }},
		{name: "short2", estimate: base, build: func() method4.Plan { return must(indexpanel.PackShortMask(cols, m, k, 2)) }},
	}
	for _, entry := range []struct {
		name, source string
		order        indexpanel.TripleOrder
	}{
		{"fixed18", "fixed18", 0}, {"lookup17", "lookup17", 0}, {"join18", "join18", 0}, {"overlay17", "overlay17", 0},
		{"pairfixed", "fixed18", indexpanel.TriplePairs}, {"pairlookup", "lookup17", indexpanel.TriplePairs},
		{"pair18", "join18", indexpanel.TriplePairs}, {"pair17", "overlay17", indexpanel.TriplePairs},
		{"chain17", "overlay17", indexpanel.TripleChain}, {"star17", "overlay17", indexpanel.TripleStar},
	} {
		estimate := base
		if entry.source == "join18" || entry.source == "overlay17" {
			estimate = 16*m + (512 << 10)
		}
		specs = append(specs, seriesPlan{name: entry.name, estimate: estimate, build: func() method4.Plan {
			var q indexpanel.Product
			switch entry.source {
			case "fixed18":
				q = must(indexpanel.PackTightHoles(cols, m, k, 18))
			case "lookup17":
				q = must(indexpanel.PackLookupHoles(cols, m, k))
			case "join18":
				q = must(indexpanel.PackJoinedHoles(cols, m, k, indexpanel.Join18))
			case "overlay17":
				q = must(indexpanel.PackJoinedHoles(cols, m, k, indexpanel.JoinShared))
			default:
				panic("unknown triple layout")
			}
			if entry.order != 0 {
				q = must(indexpanel.ScheduleHoles(q, entry.order))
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
	direct, err := indexpanel.DirectPositions16(cols, m, k, 16)
	add("direct16", direct, err)
	for _, s := range specs {
		add(s.name, s.build(), nil)
	}
	return nil
}
