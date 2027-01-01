package main

import (
	"fmt"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

var duetMethods func(*rowData) []single.Method

func duetCases() []rectCase {
	var out []rectCase
	for i, tag := range []string{"", "-a", "-b"} {
		for _, k := range []int{512, 768, 1024, 1152} {
			out = append(out, rectCase{fmt.Sprintf("duet-%d%s", k, tag), 1440, k, 1440, []uint64{100553, 101553, 102553}[i]})
		}
	}
	return out
}

func duetJobs() []benchpair.Job {
	if duetMethods == nil || single.BLASSequence == nil {
		panic("-duet needs GOEXPERIMENT=simd and Accelerate")
	}
	var jobs []benchpair.Job
	for _, c := range duetCases() {
		jobs = append(jobs, benchpair.Job{Name: c.name, Group: "duet", M: c.m, K: c.k, N: c.n, Methods: func() []single.Method { return duetMethods(drawRows(c)) }})
	}
	return jobs
}
