package main

import "fmatrix/internal/benchpair"

type prefixInputs struct {
	m, k, h int
	mixed   bool
	code    [benchpair.Changes][]byte
	packed  [benchpair.Changes][]float32
}

func prefixTable(mixed bool) (t [243][2]float32) {
	for i := range t {
		var x [5]int32
		for j, y := range tritTable[i] {
			x[j] = int32(y)
		}
		z := prefixEncode(x, mixed)
		t[i] = [2]float32{float32(z[0]) * scaledUnit, float32(z[1]) * scaledUnit}
	}
	return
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

// Split the rare exact retry into chunks so the signed 64-bit accumulator
// and the biased result stay in range. The last chunk uses the same table.
func prefixRepair(table *roomRepair, a []float32, code []byte, h, col int) (x [5]int) {
	for start := 0; start < len(a); start += 3072 {
		var z int64
		for i := start; i < min(len(a), start+3072); i++ {
			z += int64(a[i]) * table.lookup[code[i*h+col]]
		}
		for j, y := range table.restore(z) {
			x[j] += y
		}
	}
	return
}
