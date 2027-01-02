package main

import (
	"fmt"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

var tallMethods func(*rowData) []single.Method

func tallCases() []rectCase {
	var cases []rectCase
	for i, tag := range []string{"", "-a", "-b"} {
		for _, k := range []int{1024, 1536, 2048, 3072} {
			cases = append(cases, rectCase{fmt.Sprintf("tall-%d%s", k, tag), 8192, k, 160, []uint64{145553, 146553, 147553}[i]})
		}
	}
	return cases
}

func tallJobs() []benchpair.Job {
	if tallMethods == nil || single.BLASSequence == nil {
		panic("-tall needs GOEXPERIMENT=simd and Accelerate")
	}
	var jobs []benchpair.Job
	for _, c := range tallCases() {
		jobs = append(jobs, benchpair.Job{Name: c.name, Group: "tall", M: c.m, K: c.k, N: c.n, Methods: func() []single.Method { return tallMethods(drawReProduct(c)) }})
	}
	return jobs
}
