package main

import (
	"fmatrix/factorgrid"
	"fmatrix/productgrid"
)

type factorProgram interface {
	WorkLen() int
	Mul([]int64, []int64, int, []int64) error
	Stats() factorgrid.Stats
	RetainedBytes() uint64
}

func asFactorPlan(p factorProgram, err error) plan {
	if err != nil {
		panic(err)
	}
	s := p.Stats()
	return plan{fixedWork: true, words: p.WorkLen(), mulCount: s.Multiplies, addCount: s.Additions,
		bytes: p.RetainedBytes(), mul: func(y, x, w []int64, n int) {
			if err := p.Mul(y, x, n, w); err != nil {
				panic(err)
			}
		}}
}

func factorMethods() []recipe {
	return []recipe{
		{"dense", dense},
		{"plain", func(f fixture) plan { return asFactorPlan(factorgrid.Compile(f.data, f.m, f.m)) }},
		{"dictionary", func(f fixture) plan { return asFactorPlan(factorgrid.CompileShared(f.data, f.m, f.m)) }},
	}
}
func flexibleMethods() []recipe {
	return []recipe{
		{"flex", func(f fixture) plan { return asGridPlan(productgrid.CompileFlexible(f.data, f.m)) }},
		{"packed", func(f fixture) plan {
			p, err := productgrid.CompileFlexible(f.data, f.m)
			if err != nil {
				panic(err)
			}
			return asGridPlan(p.Packed(), nil)
		}},
	}
}
func parityStudy(s paritySpec) studyInput {
	f, v := s.input()
	p := studyInput{f: f.fixture, query: f.query, metadata: []int{s.k, int(s.base), int(f.limit), s.tables(v)},
		oracles: map[string]bool{"natural": true}}
	p.product = append(factorMethods(), flexibleMethods()...)
	p.product = append(p.product, recipe{"natural", func(fixture) plan { return v.natural() }})
	for i, name := range []string{"axis", "pair", "overlap"} {
		p.product = append(p.product, recipe{name, func(f fixture) plan {
			return asFactorPlan(factorgrid.CompileParity(f.data, f.m, f.m, factorgrid.ParityMethod(i)))
		}})
	}
	return p
}

func runParity(phase, health string, seed uint64, smoke bool) {
	var cases []studyCase
	for _, s := range parityCases() {
		cases = append(cases, studyCase{s.name(), s.group(), 1 << s.k, func() studyInput { return parityStudy(s) }})
	}
	runStudy(cases, []string{"axes", "base", "input_limit", "tables"}, "axis", phase, health, seed, smoke)
}
