package main

import (
	"fmt"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

var slabMethods func(*rowData) []single.Method

func slabCases() []rectCase {
	var out []rectCase
	for i, tag := range []string{"", "-a", "-b"} {
		for _, k := range []int{512, 768, 1024, 1152} {
			out = append(out, rectCase{fmt.Sprintf("slab-%d%s", k, tag), 1536, k, 1536, []uint64{85553, 86553, 87553}[i]})
		}
	}
	return out
}

func slabJobs() []benchpair.Job {
	if slabMethods == nil || single.BLASSequence == nil {
		panic("-slab needs GOEXPERIMENT=simd and Accelerate")
	}
	var jobs []benchpair.Job
	for _, c := range slabCases() {
		jobs = append(jobs, benchpair.Job{Name: c.name, Group: "slab", M: c.m, K: c.k, N: c.n, Methods: func() []single.Method { return slabMethods(drawRows(c)) }})
	}
	return jobs
}
