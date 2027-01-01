package main

import (
	"fmt"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

var joinedMethods func(*rowData) []single.Method

func joinedCases() []rectCase {
	var out []rectCase
	for i, tag := range []string{"", "-a", "-b"} {
		for _, k := range []int{512, 640, 768, 1024} {
			out = append(out, rectCase{fmt.Sprintf("joined-%d%s", k, tag), 1440, k, 1440, []uint64{118553, 119553, 120553}[i]})
		}
	}
	return out
}

func joinedJobs() []benchpair.Job {
	if joinedMethods == nil || single.BLASSequence == nil {
		panic("-joined needs GOEXPERIMENT=simd and Accelerate")
	}
	var jobs []benchpair.Job
	for _, c := range joinedCases() {
		jobs = append(jobs, benchpair.Job{Name: c.name, Group: "joined", M: c.m, K: c.k, N: c.n, Methods: func() []single.Method { return joinedMethods(drawRows(c)) }})
	}
	return jobs
}
