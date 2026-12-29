package main

import "fmatrix/factorgrid"

func (s layerSpec) study() studyInput {
	f, v := s.input()
	d := studyInput{f: f.fixture, query: f.query,
		metadata: []int{s.k, s.r, s.base, s.extra, int(f.limit)},
		oracles:  map[string]bool{"stream": true, "cube": true, "trim": true}}
	d.product = []recipe{{"dense", dense}, {"stream", func(fixture) plan { return s.stream(v) }}}
	if s.r > 2 && s.base > 0 {
		d.product = append(d.product, recipe{"cube", func(fixture) plan { return s.cube(v) }})
	}
	if s.r > 2 && s.base == 2 {
		d.product = append(d.product, recipe{"trim", func(fixture) plan { return s.trim(v) }})
	}
	add := func(name string, method factorgrid.JohnsonMethod) {
		d.product = append(d.product, recipe{name, func(f fixture) plan {
			if s.base > 0 && name != "radial" {
				return asFactorPlan(factorgrid.CompileJohnsonMethod(f.data, f.m, f.m, method))
			}
			z, err := factorgrid.RecognizeRadial(f.data, f.m, f.m)
			if err != nil {
				panic(err)
			}
			return asFactorPlan(z.Compile(method))
		}})
	}
	add("subset", factorgrid.SubsetSums)
	if s.base > 0 {
		add("radial", factorgrid.SubsetSums)
	}
	if s.r == 2 {
		add("degree", factorgrid.EdgeDegrees)
		add("two", factorgrid.TwoAnchors)
		add("three", factorgrid.ThreeAnchors)
	} else {
		add("dual", factorgrid.DualSums)
		add("pairs", factorgrid.ComplementPairs)
		add("pruned", factorgrid.PrunedPairs)
		add("split", factorgrid.SplitPairs)
		if s.base == 2 {
			add("redirect", factorgrid.RedirectPairs)
		}
	}
	return d
}

func runLayers(phase, health string, seed uint64, smoke bool) {
	var cases []studyCase
	for _, s := range layerCases() {
		cases = append(cases, studyCase{s.name(), s.group(), s.size(), s.study})
	}
	runStudy(cases, []string{"points", "weight", "base", "extra", "input_limit"}, "subset", phase, health, seed, smoke)
}
