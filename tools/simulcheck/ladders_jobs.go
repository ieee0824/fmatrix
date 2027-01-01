package main

import (
	"fmt"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

var laddersMethods func(*rowData) []single.Method

func laddersCases() []rectCase {
	var out []rectCase
	for i, tag := range []string{"", "-a", "-b"} {
		for _, k := range []int{1536, 2048, 2560, 2895} {
			out = append(out, rectCase{fmt.Sprintf("ladders-%d%s", k, tag), 1120, k, 1120, []uint64{109553, 110553, 111553}[i]})
		}
	}
	return out
}

func laddersJobs() []benchpair.Job {
	if laddersMethods == nil || single.BLASSequence == nil {
		panic("-ladders needs GOEXPERIMENT=simd and Accelerate")
	}
	var jobs []benchpair.Job
	for _, c := range laddersCases() {
		jobs = append(jobs, benchpair.Job{Name: c.name, Group: "ladders", M: c.m, K: c.k, N: c.n, Methods: func() []single.Method { return laddersMethods(longCase{c, "uniform"}.draw()) }})
	}
	return jobs
}
