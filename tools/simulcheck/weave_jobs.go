package main

import (
	"fmt"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

var weaveMethods func(*rowData) []single.Method

func weaveCases() []rectCase {
	var cases []rectCase
	for i, tag := range []string{"", "-a", "-b"} {
		for _, k := range []int{800, 896, 1024, 1152} {
			cases = append(cases, rectCase{fmt.Sprintf("weave-%d%s", k, tag), 1920, k, 1920, []uint64{142553, 143553, 144553}[i]})
		}
	}
	return cases
}

func weaveJobs() []benchpair.Job {
	if weaveMethods == nil || single.BLASSequence == nil {
		panic("-weave needs GOEXPERIMENT=simd and Accelerate")
	}
	var jobs []benchpair.Job
	for _, c := range weaveCases() {
		jobs = append(jobs, benchpair.Job{Name: c.name, Group: "weave", M: c.m, K: c.k, N: c.n, Methods: func() []single.Method { return weaveMethods(drawReProduct(c)) }})
	}
	return jobs
}
