package main

import (
	"fmt"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

var turnMethods func(*rowData) []single.Method

func turnCases() []rectCase {
	var cases []rectCase
	for i, tag := range []string{"", "-a", "-b"} {
		for _, k := range []int{1536, 1792, 1920, 2048} {
			cases = append(cases, rectCase{fmt.Sprintf("turn-%d%s", k, tag), 5120, k, 240, []uint64{151553, 152553, 153553}[i]})
		}
	}
	return cases
}

func turnJobs() []benchpair.Job {
	if turnMethods == nil || single.BLASSequence == nil {
		panic("-turn needs GOEXPERIMENT=simd and Accelerate")
	}
	var jobs []benchpair.Job
	for _, c := range turnCases() {
		jobs = append(jobs, benchpair.Job{Name: c.name, Group: "turn", M: c.m, K: c.k, N: c.n, Methods: func() []single.Method { return turnMethods(drawReProduct(c)) }})
	}
	return jobs
}
