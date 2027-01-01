package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
	"fmt"
)

var carryMethods func(*rowData) []single.Method

func carryCases() []rectCase {
	var out []rectCase
	for i, tag := range []string{"", "-a", "-b"} {
		for _, k := range []int{288, 320, 512, 640, 768, 1024} {
			out = append(out, rectCase{fmt.Sprintf("carry-%d%s", k, tag), 1536, k, 1536, []uint64{52553, 53553, 54553}[i]})
		}
	}
	return out
}

func carryJobs() []benchpair.Job {
	if carryMethods == nil || single.BLASSequence == nil {
		panic("-carry needs GOEXPERIMENT=simd and Accelerate")
	}
	var jobs []benchpair.Job
	for _, c := range carryCases() {
		jobs = append(jobs, benchpair.Job{Name: c.name, Group: "carry", M: c.m, K: c.k, N: c.n, Methods: func() []single.Method { return carryMethods(drawRows(c)) }})
	}
	return jobs
}
