//go:build chainbench && !purego

package main

import (
	"fmatrix/internal/indexpanel"
	"fmatrix/internal/method4"
)

func spansTrials(p *problem, dst []int32, cols []byte, dense func() method4.Plan, add func(string, method4.Plan, error), pack bool) []trial {
	return subsetTrials(p, dst, cols, dense, add, pack, true)
}

func appendSpanPlans(specs []seriesPlan, cols []byte, m, k int, must func(method4.Plan, error) method4.Plan) []seriesPlan {
	for _, name := range []string{"ordruns", "runs", "seenruns", "groupruns", "trimruns"} {
		specs = append(specs, seriesPlan{name: name, estimate: m*64 + (2 << 20), build: func() method4.Plan {
			var p *indexpanel.SubsetTables
			var ok bool
			switch name {
			case "seenruns":
				q, err := indexpanel.PackObservedSubsets(cols, m, k, 16)
				if err != nil {
					panic(err)
				}
				p, ok = q, true
			case "groupruns":
				p, ok = indexpanel.TryGroupedSubsets(cols, m, k)
			default:
				o := indexpanel.TransferOptions{MaxRewrites: m / 4, UsedOnly: name == "trimruns"}
				p, ok = indexpanel.TryTransferSubsets(cols, m, k, o)
			}
			if ok {
				return p.Runs(name == "ordruns")
			}
			return must(indexpanel.PackDegree16(cols, m, k, 3))
		}})
	}
	for _, name := range []string{"ordorbit", "orbit"} {
		specs = append(specs, seriesPlan{name: name, estimate: m*64 + (1 << 20), build: func() method4.Plan {
			if q, ok := indexpanel.TryOrbitSubsets(cols, m, k, m/4, name == "ordorbit"); ok {
				return q
			}
			return must(indexpanel.PackDegree16(cols, m, k, 3))
		}})
	}
	return specs
}
