package main

import (
	"fmt"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

var scaledMethods func(*rowData) []single.Method

func scaledCases() []rectCase {
	var out []rectCase
	for i, tag := range []string{"", "-a", "-b"} {
		for _, k := range []int{512, 768, 1024, 1152} {
			out = append(out, rectCase{fmt.Sprintf("scaled-%d%s", k, tag), 1536, k, 1536, []uint64{88553, 89553, 90553}[i]})
		}
	}
	return out
}

func scaledJobs() []benchpair.Job {
	if scaledMethods == nil || single.BLASSequence == nil {
		panic("-scaled needs GOEXPERIMENT=simd and Accelerate")
	}
	var jobs []benchpair.Job
	for _, c := range scaledCases() {
		jobs = append(jobs, benchpair.Job{Name: c.name, Group: "scaled", M: c.m, K: c.k, N: c.n, Methods: func() []single.Method { return scaledMethods(drawRows(c)) }})
	}
	return jobs
}
