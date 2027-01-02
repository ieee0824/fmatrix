package main

import (
	"fmt"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

var prefixMethods func(*rowData) []single.Method

func prefixCases() []rectCase {
	var cases []rectCase
	for i, tag := range []string{"", "-a", "-b"} {
		for _, k := range []int{4096, 8192, 16384, 32768} {
			cases = append(cases, rectCase{fmt.Sprintf("prefix-%d%s", k, tag), 640, k, 640, []uint64{130553, 131553, 132553}[i]})
		}
	}
	return cases
}

func prefixJobs() []benchpair.Job {
	if prefixMethods == nil || single.BLASSequence == nil {
		panic("-prefix needs GOEXPERIMENT=simd and Accelerate")
	}
	var jobs []benchpair.Job
	for _, c := range prefixCases() {
		jobs = append(jobs, benchpair.Job{Name: c.name, Group: "prefix", M: c.m, K: c.k, N: c.n, Methods: func() []single.Method { return prefixMethods(drawTritProduct(c, prefixMax)) }})
	}
	return jobs
}
