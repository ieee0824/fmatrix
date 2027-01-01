package main

import (
	"fmt"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

var quartetMethods func(*rowData) []single.Method

func quartetCases() []rectCase {
	var out []rectCase
	for i, tag := range []string{"", "-a", "-b"} {
		for _, k := range []int{640, 768, 1024, 1152} {
			out = append(out, rectCase{fmt.Sprintf("quartet-%d%s", k, tag), 1536, k, 1536, []uint64{73553, 74553, 75553}[i]})
		}
	}
	return out
}

func quartetJobs() []benchpair.Job {
	if quartetMethods == nil || single.BLASSequence == nil {
		panic("-quartet needs GOEXPERIMENT=simd and Accelerate")
	}
	var jobs []benchpair.Job
	for _, c := range quartetCases() {
		jobs = append(jobs, benchpair.Job{Name: c.name, Group: "quartet", M: c.m, K: c.k, N: c.n, Methods: func() []single.Method { return quartetMethods(drawRows(c)) }})
	}
	return jobs
}
