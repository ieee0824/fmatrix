package main

import (
	"fmt"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

var leanMethods func(*rowData) []single.Method

func leanCases() []rectCase {
	var cases []rectCase
	for i, tag := range []string{"", "-a", "-b"} {
		for _, k := range []int{1024, 1536, 2048, 3072} {
			cases = append(cases, rectCase{fmt.Sprintf("lean-%d%s", k, tag), 8192, k, 160, []uint64{148553, 149553, 150553}[i]})
		}
	}
	return cases
}

func leanJobs() []benchpair.Job {
	if leanMethods == nil || single.BLASSequence == nil {
		panic("-lean needs GOEXPERIMENT=simd and Accelerate")
	}
	var jobs []benchpair.Job
	for _, c := range leanCases() {
		jobs = append(jobs, benchpair.Job{Name: c.name, Group: "lean", M: c.m, K: c.k, N: c.n, Methods: func() []single.Method { return leanMethods(drawReProduct(c)) }})
	}
	return jobs
}
