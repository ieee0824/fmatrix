package main

import (
	"fmt"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

var fifthMethods func(*rowData) []single.Method

func fifthCases() []rectCase {
	var out []rectCase
	for i, tag := range []string{"", "-a", "-b"} {
		for _, k := range []int{512, 768, 1024, 1152} {
			out = append(out, rectCase{fmt.Sprintf("fifth-%d%s", k, tag), 1440, k, 1440, []uint64{97553, 98553, 99553}[i]})
		}
	}
	return out
}

func fifthJobs() []benchpair.Job {
	if fifthMethods == nil || single.BLASSequence == nil {
		panic("-fifth needs GOEXPERIMENT=simd and Accelerate")
	}
	var jobs []benchpair.Job
	for _, c := range fifthCases() {
		jobs = append(jobs, benchpair.Job{Name: c.name, Group: "fifth", M: c.m, K: c.k, N: c.n, Methods: func() []single.Method { return fifthMethods(drawRows(c)) }})
	}
	return jobs
}
