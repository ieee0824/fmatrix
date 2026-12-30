package main

import "fmatrix/factorgrid"

// Reuse the original fixtures, including endpoint permutations,
// scales, four changing inputs per width and the exactness bound.
func exchangeStudy(s paritySpec) studyInput {
	f, _ := s.input()
	d := studyInput{f: f.fixture, query: f.query, metadata: []int{s.k, int(s.base), int(f.limit)}}
	d.product = []recipe{{"dense", dense}}
	add := func(name string, method factorgrid.ParityMethod) {
		d.product = append(d.product, recipe{name, func(f fixture) plan {
			return asFactorPlan(factorgrid.CompileParity(f.data, f.m, f.m, method))
		}})
	}
	add("axis", factorgrid.AxisByAxis)
	add("pair", factorgrid.DisjointPairs)
	add("overlap", factorgrid.Overlap)
	add("ends", factorgrid.EndOverlap)
	add("fused", factorgrid.FusedOverlap)
	return d
}

func runExchanges(phase, health string, seed uint64, smoke bool) {
	if phase != "counts" && phase != "product" {
		panic("exchange: compare evaluation only")
	}
	var cases []studyCase
	for _, s := range parityCases() {
		cases = append(cases, studyCase{s.name(), s.group(), 1 << s.k, func() studyInput { return exchangeStudy(s) }})
	}
	runStudy(cases, []string{"axes", "base", "input_limit"}, "pair", phase, health, seed, smoke)
}
