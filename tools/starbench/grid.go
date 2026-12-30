package main

import "fmatrix/productgrid"

type gridProgram interface {
	WorkLen() int
	Mul([]int64, []int64, int, []int64) error
	Stats() productgrid.Stats
	RetainedBytes() uint64
}

func asGridPlan(p gridProgram, e error) plan {
	if e != nil {
		panic(e)
	}
	s := p.Stats()
	return plan{fixedWork: true, words: p.WorkLen(), mulCount: s.Multiplies, addCount: s.Additions,
		bytes: p.RetainedBytes(), mul: func(y, x, w []int64, n int) {
			if err := p.Mul(y, x, n, w); err != nil {
				panic(err)
			}
		}}
}
func recoverGrid(d fixture) *productgrid.Matrix {
	p, e := productgrid.CompilePeaks(d.data, d.m)
	if e != nil {
		panic(e)
	}
	return p
}

func gridStudy(s gridSpec) studyInput {
	v := s.truth()
	x := s.input(v)
	d := studyInput{f: x.fixture, query: x.query, oracles: map[string]bool{"tensor": true, "implicit": true}}
	bits, ones, others := 0, 0, 0
	singles := make(map[int64]bool)
	for _, a := range s.factors {
		if a.Width != 2 {
			continue
		}
		bits++
		if s.symbol() {
			continue
		}
		if singles[a.Delta] {
			if a.Delta == 1 {
				ones++
			} else {
				others++
			}
		}
		singles[a.Delta] = !singles[a.Delta]
	}
	d.metadata = []int{len(s.factors), bits, ones, others, int(x.limit)}
	d.product = []recipe{
		{"dense", dense},
		{"tensor", func(fixture) plan { return v.program(false) }},
		{"implicit", func(fixture) plan { return v.program(true) }},
		{"flex", func(f fixture) plan { return asGridPlan(productgrid.CompileFlexible(f.data, f.m)) }},
	}
	if bits > 0 {
		d.product = append(d.product, recipe{"packed", func(f fixture) plan {
			p, e := productgrid.CompileFlexible(f.data, f.m)
			if e != nil {
				panic(e)
			}
			return asGridPlan(p.Packed(), nil)
		}})
	}
	if !s.symbol() {
		d.product = append(d.product, recipe{"interval", func(f fixture) plan { return asGridPlan(productgrid.Compile(f.data, f.m)) }},
			recipe{"peaks", func(f fixture) plan { return asGridPlan(recoverGrid(f), nil) }})
		if bits > 0 {
			d.product = append(d.product, recipe{"direct", func(f fixture) plan { return asGridPlan(recoverGrid(f).DirectPairs(), nil) }})
		}
		if ones+others > 0 {
			add := func(name string, m productgrid.Fusion) {
				d.product = append(d.product, recipe{name, func(f fixture) plan { return asGridPlan(recoverGrid(f).FusePairs(m)) }})
			}
			add("joint", productgrid.FuseDirect)
			add("shared", productgrid.FuseShared)
			add("outer", productgrid.FuseOuter)
			if ones > 0 && others > 0 {
				add("minops", productgrid.FuseMinOps)
			}
		}
	}
	return d
}
func runGrid(phase, health string, seed uint64, smoke bool) {
	var cases []studyCase
	for _, s := range gridCases() {
		cases = append(cases, studyCase{s.name(), s.family, s.order(), func() studyInput { return gridStudy(s) }})
	}
	runStudy(cases, []string{"axes", "binary", "ones_pairs", "other_pairs", "input_limit"}, "flex", phase, health, seed, smoke)
}
