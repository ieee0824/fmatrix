package main

import (
	"fmt"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

var marginMethods func(*rowData) []single.Method

func marginCases() []rectCase {
	var out []rectCase
	for i, tag := range []string{"", "-a", "-b"} {
		for _, k := range []int{288, 320, 352, 384, 400, 416} {
			out = append(out, rectCase{fmt.Sprintf("margin-%d%s", k, tag), 1536, k, 1536, []uint64{67553, 68553, 69553}[i]})
		}
	}
	return out
}

func marginJobs() []benchpair.Job {
	if marginMethods == nil || single.BLASSequence == nil {
		panic("-margin needs GOEXPERIMENT=simd and Accelerate")
	}
	var jobs []benchpair.Job
	for _, c := range marginCases() {
		jobs = append(jobs, benchpair.Job{Name: c.name, Group: "margin", M: c.m, K: c.k, N: c.n, Methods: func() []single.Method { return marginMethods(drawRows(c)) }})
	}
	return jobs
}
