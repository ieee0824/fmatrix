package main

import (
	"fmt"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

var sixsumMethods func(*rowData) []single.Method

func sixsumCases() []rectCase {
	var cases []rectCase
	for i, tag := range []string{"", "-a", "-b"} {
		for _, k := range []int{896, 1024, 1088, 1152} {
			cases = append(cases, rectCase{fmt.Sprintf("sixsum-%d%s", k, tag), 2112, k, 2112, []uint64{136553, 137553, 138553}[i]})
		}
	}
	return cases
}

func sixsumJobs() []benchpair.Job {
	if sixsumMethods == nil || single.BLASSequence == nil {
		panic("-sixsum needs GOEXPERIMENT=simd and Accelerate")
	}
	var jobs []benchpair.Job
	for _, c := range sixsumCases() {
		jobs = append(jobs, benchpair.Job{Name: c.name, Group: "sixsum", M: c.m, K: c.k, N: c.n, Methods: func() []single.Method { return sixsumMethods(drawRows(c)) }})
	}
	return jobs
}
