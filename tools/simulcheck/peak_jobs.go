package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
	"fmt"
)

var peakMethods func(*rowData) []single.Method

func peakCases() []rectCase {
	var out []rectCase
	for i, tag := range []string{"", "-a", "-b"} {
		for _, k := range []int{512, 768, 1024, 1152} {
			out = append(out, rectCase{fmt.Sprintf("peak-%d%s", k, tag), 1536, k, 1536, []uint64{61553, 62553, 63553}[i]})
		}
	}
	return out
}

func peakJobs() []benchpair.Job {
	if peakMethods == nil || single.BLASSequence == nil {
		panic("-peak needs GOEXPERIMENT=simd and Accelerate")
	}
	var jobs []benchpair.Job
	for _, c := range peakCases() {
		jobs = append(jobs, benchpair.Job{Name: c.name, Group: "peak", M: c.m, K: c.k, N: c.n, Methods: func() []single.Method { return peakMethods(drawRows(c)) }})
	}
	return jobs
}
