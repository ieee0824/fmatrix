package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

// Diagnostic only. All variants call identical BLAS kernels on four
// contiguous right operands, overwriting the same output. No decoder.
type callCase struct {
	name    string
	m, k, n int
	pack    bool
}

var callCases = []callCase{
	{"small", 128, 128, 128, false},
	{"dense384", 384, 384, 384, false},
	{"dense512", 512, 512, 512, false},
	{"packed512", 256, 512, 512, true},
	{"panel512", 64, 512, 512, true},
}

func (c callCase) methods() []single.Method {
	m := c.m
	if c.pack {
		m *= 2
	}
	r := drawRows(rectCase{c.name, m, c.k, c.n, 553})
	out, sz := make([]float32, c.m*c.n), c.k*c.n
	left, flat := make([]float32, c.m*c.k), make([]float32, sz*(2*benchpair.Changes-1))
	for i := range left {
		v := int32(r.a[i])
		if c.pack {
			v += 4096 * int32(r.a[len(left)+i])
		}
		left[i] = float32(v)
	}
	for i := range flat {
		flat[i] = float32(r.b[(i/sz)%benchpair.Changes][i%sz])
	}
	sequence := func(start int) func(int) {
		return single.BLASSequence(out, left, flat[start*sz:], c.m, c.k, c.n, c.k, false, benchpair.Changes)
	}
	direct := func(start int) {
		for j := range benchpair.Changes {
			single.SGEMM(out, left, flat[(start+j)*sz:], c.m, c.k, c.n, c.k)
		}
	}
	// Verify each possible last right operand under both drivers.
	for j := range benchpair.Changes {
		seq := sequence(j)
		end := (j + benchpair.Changes - 1) % benchpair.Changes
		for _, trial := range []func(){func() { direct(j) }, func() { seq(1) }, func() { seq(2) }} {
			for i := range out {
				out[i] = 1 << 25
			}
			trial()
			for i, x := range out {
				z := r.want[end][i]
				if c.pack {
					z += 4096 * r.want[end][i+len(out)]
				}
				if x != float32(z) {
					panic("BLAS sequence did not return expected last matrix")
				}
			}
		}
	}
	loop := sequence(0)
	return []single.Method{
		{Name: "dense", Run: func() { direct(0) }},
		{Name: "four", Run: func() { loop(1) }},
		{Name: "loop", Run: func() { loop(1) }, Batch: loop},
	}
}

func callJobs() []benchpair.Job {
	if single.SGEMM == nil || single.BLASSequence == nil {
		panic("-calls needs Accelerate")
	}
	var jobs []benchpair.Job
	for _, c := range callCases {
		jobs = append(jobs, benchpair.Job{Name: c.name, Group: "calls", M: c.m, K: c.k, N: c.n, Methods: c.methods})
	}
	return jobs
}
