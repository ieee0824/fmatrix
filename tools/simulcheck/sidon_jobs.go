package main

import (
	"fmt"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

var sidonMethods func(*rowData) []single.Method

func sidonCases() []rectCase {
	var cases []rectCase
	for i, tag := range []string{"", "-a", "-b"} {
		for _, k := range []int{768, 896, 1024, 1088} {
			cases = append(cases, rectCase{fmt.Sprintf("sidon-%d%s", k, tag), 2112, k, 2112, []uint64{133553, 134553, 135553}[i]})
		}
	}
	return cases
}

func sidonJobs() []benchpair.Job {
	if sidonMethods == nil || single.BLASSequence == nil {
		panic("-sidon needs GOEXPERIMENT=simd and Accelerate")
	}
	var jobs []benchpair.Job
	for _, c := range sidonCases() {
		jobs = append(jobs, benchpair.Job{Name: c.name, Group: "sidon", M: c.m, K: c.k, N: c.n, Methods: func() []single.Method { return sidonMethods(drawRows(c)) }})
	}
	return jobs
}
