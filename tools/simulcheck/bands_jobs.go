package main

import (
	"fmt"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

var bandsMethods func(*rowData) []single.Method

func bandsCases() []rectCase {
	var out []rectCase
	for i, tag := range []string{"", "-a", "-b"} {
		for _, k := range []int{512, 768, 1024, 1152} {
			out = append(out, rectCase{fmt.Sprintf("bands-%d%s", k, tag), 1536, k, 1536, []uint64{79553, 80553, 81553}[i]})
		}
	}
	return out
}

func bandsJobs() []benchpair.Job {
	if bandsMethods == nil || single.BLASSequence == nil {
		panic("-bands needs GOEXPERIMENT=simd and Accelerate")
	}
	var jobs []benchpair.Job
	for _, c := range bandsCases() {
		jobs = append(jobs, benchpair.Job{Name: c.name, Group: "bands", M: c.m, K: c.k, N: c.n, Methods: func() []single.Method { return bandsMethods(drawRows(c)) }})
	}
	return jobs
}
