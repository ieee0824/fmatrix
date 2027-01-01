package main

import (
	"fmt"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

var coupleMethods func(*rowData) []single.Method

func coupleCases() []rectCase {
	var out []rectCase
	for i, tag := range []string{"", "-a", "-b"} {
		for _, k := range []int{384, 512, 640, 768, 1024} {
			out = append(out, rectCase{fmt.Sprintf("couple-%d%s", k, tag), 1440, k, 1440, []uint64{115553, 116553, 117553}[i]})
		}
	}
	return out
}

func coupleJobs() []benchpair.Job {
	if coupleMethods == nil || single.BLASSequence == nil {
		panic("-couple needs GOEXPERIMENT=simd and Accelerate")
	}
	var jobs []benchpair.Job
	for _, c := range coupleCases() {
		jobs = append(jobs, benchpair.Job{Name: c.name, Group: "couple", M: c.m, K: c.k, N: c.n, Methods: func() []single.Method { return coupleMethods(drawRows(c)) }})
	}
	return jobs
}
