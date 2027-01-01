package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
	"fmt"
)

var chainMethods func(*rowData) []single.Method

// Control with independent groups and fixed coefficients. Use the same
// generous multiplier as spare when there is enough room. K <= 1024,
// b=127 and m=9 guarantee this even for a fully dense left operand.
func (r *rowData) independentChecks() *carryRows {
	if r.k > 1024 || r.m%3 != 0 {
		panic("fixed carry shape")
	}
	p := r.carryRows()
	p.packets = p.packets[:0]
	h := p.h
	for start := 0; start < h; start += 3 {
		count := min(3, h-start)
		t := 1
		for i := start; i < start+count; i++ {
			t *= 9
			for k := range r.k {
				off := i*r.k + k
				p.left[off] = float32(int(r.a[off]) + 127*(int(r.a[off+h*r.k])+127*int(r.a[off+2*h*r.k])))
			}
		}
		pk := carryPacket{start, count, 127, 9, t, (2*(t-1) + 126) / 127}
		idx := (h + len(p.packets)) * r.k
		if !pk.auxiliary(p.left[idx:][:r.k], r, h) {
			panic("fixed carry budget")
		}
		p.packets = append(p.packets, pk)
	}
	return p
}

func chainCases() []rectCase {
	var out []rectCase
	for i, tag := range []string{"", "-a", "-b"} {
		for _, n := range []int{384, 1536} {
			out = append(out, rectCase{fmt.Sprintf("chain-%d%s", n, tag), n, 1024, n, []uint64{55553, 56553, 57553}[i]})
		}
	}
	return out
}
func chainJobs() []benchpair.Job {
	if chainMethods == nil || single.BLASSequence == nil {
		panic("-chain needs GOEXPERIMENT=simd and Accelerate")
	}
	var jobs []benchpair.Job
	for _, c := range chainCases() {
		jobs = append(jobs, benchpair.Job{Name: c.name, Group: "chain", M: c.m, K: c.k, N: c.n, Methods: func() []single.Method { return chainMethods(drawRows(c)) }})
	}
	return jobs
}
