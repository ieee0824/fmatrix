//go:build chainbench && !purego

package main

import (
	"strconv"

	"fmatrix/internal/indexpanel"
	"fmatrix/internal/method4"
)

func mobilityTrials(p *problem, dst []int32, cols []byte, dense func() method4.Plan, add func(string, method4.Plan, error), pack bool) []trial {
	return subsetTrials(p, dst, cols, dense, add, pack, false)
}

func subsetTrials(p *problem, dst []int32, cols []byte, dense func() method4.Plan, add func(string, method4.Plan, error), pack, spans bool) []trial {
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
	for g := 4; g <= 5; g++ {
		specs = append(specs, seriesPlan{name: "degree" + strconv.Itoa(g), estimate: m*16 + (128 << 10),
			build: func() method4.Plan { return must(indexpanel.PackDegree16(cols, m, k, g)) }})
	}
	names := []string{"vecbits", "observed", "grouped", "nomove", "transfer", "trimmed"}
	if spans {
		names = []string{"vecbits", "observed", "grouped", "trimmed", "transfer"}
	}
	for _, name := range names {
		specs = append(specs, seriesPlan{name: name, estimate: m*64 + (1 << 20), build: func() method4.Plan {
			switch name {
			case "vecbits":
				o := indexpanel.RepairOptions{Groups: 3, Windows: 8, RowsPerWindow: 64, MaxExceptions: m / 4, Compact: true}
				if q, ok := indexpanel.TryRepairProjection(cols, m, k, 16, o); ok {
					return q.Accelerated()
				}
			case "observed":
				return must(indexpanel.PackObservedSubsets(cols, m, k, 16))
			case "grouped":
				if q, ok := indexpanel.TryGroupedSubsets(cols, m, k); ok {
					return q
				}
			default:
				o := indexpanel.TransferOptions{MaxRewrites: m / 4, NoMove: name == "nomove", UsedOnly: name == "trimmed"}
				if q, ok := indexpanel.TryTransferSubsets(cols, m, k, o); ok {
					return q
				}
			}
			return must(indexpanel.PackDegree16(cols, m, k, 3))
		}})
	}
	if spans {
		specs = appendSpanPlans(specs, cols, m, k, must)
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
