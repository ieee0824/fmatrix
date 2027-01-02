package main

import (
	"fmt"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

var recenterMethods func(*rowData) []single.Method

func recenterCases() []rectCase {
	var cases []rectCase
	for i, tag := range []string{"", "-a", "-b"} {
		for _, k := range []int{4096, 8192, 16384, 32768} {
			cases = append(cases, rectCase{fmt.Sprintf("recenter-%d%s", k, tag), 1440, k, 1440, []uint64{139553, 140553, 141553}[i]})
		}
	}
	return cases
}

func recenterJobs() []benchpair.Job {
	if recenterMethods == nil || single.BLASSequence == nil {
		panic("-recenter needs GOEXPERIMENT=simd and Accelerate")
	}
	var jobs []benchpair.Job
	for _, c := range recenterCases() {
		jobs = append(jobs, benchpair.Job{Name: c.name, Group: "recenter", M: c.m, K: c.k, N: c.n, Methods: func() []single.Method { return recenterMethods(drawReProduct(c)) }})
	}
	return jobs
}
