package main

import (
	"fmt"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

var middleMethods func(*rowData) []single.Method

func middleCases() []rectCase {
	var out []rectCase
	for i, tag := range []string{"", "-a", "-b"} {
		for _, k := range []int{512, 768, 1024, 1152} {
			out = append(out, rectCase{fmt.Sprintf("middle-%d%s", k, tag), 1536, k, 1536, []uint64{82553, 83553, 84553}[i]})
		}
	}
	return out
}

func middleJobs() []benchpair.Job {
	if middleMethods == nil || single.BLASSequence == nil {
		panic("-middle needs GOEXPERIMENT=simd and Accelerate")
	}
	var jobs []benchpair.Job
	for _, c := range middleCases() {
		jobs = append(jobs, benchpair.Job{Name: c.name, Group: "middle", M: c.m, K: c.k, N: c.n, Methods: func() []single.Method { return middleMethods(drawRows(c)) }})
	}
	return jobs
}
