package main

import (
	"fmt"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

var adjacentMethods func(*rowData) []single.Method

func adjacentCases() []rectCase {
	var out []rectCase
	for i, tag := range []string{"", "-a", "-b"} {
		for _, k := range []int{512, 768, 1024, 1152} {
			out = append(out, rectCase{fmt.Sprintf("adjacent-%d%s", k, tag), 1536, k, 1536, []uint64{94553, 95553, 96553}[i]})
		}
	}
	return out
}

func adjacentJobs() []benchpair.Job {
	if adjacentMethods == nil || single.BLASSequence == nil {
		panic("-adjacent needs GOEXPERIMENT=simd and Accelerate")
	}
	var jobs []benchpair.Job
	for _, c := range adjacentCases() {
		jobs = append(jobs, benchpair.Job{Name: c.name, Group: "adjacent", M: c.m, K: c.k, N: c.n, Methods: func() []single.Method { return adjacentMethods(drawRows(c)) }})
	}
	return jobs
}
