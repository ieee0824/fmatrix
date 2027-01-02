package main

import "fmatrix/internal/benchpair"

type prefixInputs struct {
	m, k, h int
	mixed   bool
	code    [benchpair.Changes][]byte
	packed  [benchpair.Changes][]float32
}

func (r *rowData) prefixInputs(mixed bool) *prefixInputs {
	if r.n < 5 || r.n%5 != 0 || r.k < 1 || r.k > prefixMax {
		panic("prefix shape")
	}
	h := r.n / 5
	p := &prefixInputs{m: r.m, k: r.k, h: h, mixed: mixed}
	table := prefixTable(mixed)
	for j, b := range r.b {
		p.code[j] = fifthCodes(b, r.k, r.n)
		v := make([]float32, 2*h*r.k)
		for i, index := range p.code[j] {
			off := i/h*(2*h) + i%h
			v[off], v[off+h] = table[index][0], table[index][1]
		}
		p.packed[j] = v
	}
	return p
}

type prefixPlan struct {
	*prefixInputs
	steps []prefixStep
	stack []float32
	good  []int32
	fix   *roomRepair
}

func (p *prefixInputs) plan(a []int8, fixed, shortcut, stack bool) *prefixPlan {
	v := &prefixPlan{prefixInputs: p, steps: prefixSteps(a, p.m, p.k, fixed, p.mixed, shortcut), good: make([]int32, p.h), fix: roomRepairTable(min(3072, p.k))}
	if stack {
		v.stack = make([]float32, 2*p.h*p.m*len(v.steps))
	}
	return v
}
