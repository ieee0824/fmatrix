package main

import (
	"fmt"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

var twistMethods func(*rowData) []single.Method

func twistCases() []rectCase {
	var out []rectCase
	for i, tag := range []string{"", "-a", "-b"} {
		for _, k := range []int{2560, 4096, 5376, 8192} {
			out = append(out, rectCase{fmt.Sprintf("twist-%d%s", k, tag), 960, k, 960, []uint64{112553, 113553, 114553}[i]})
		}
	}
	return out
}

func twistJobs() []benchpair.Job {
	if twistMethods == nil || single.BLASSequence == nil {
		panic("-twist needs GOEXPERIMENT=simd and Accelerate")
	}
	var jobs []benchpair.Job
	for _, c := range twistCases() {
		jobs = append(jobs, benchpair.Job{Name: c.name, Group: "twist", M: c.m, K: c.k, N: c.n, Methods: func() []single.Method { return twistMethods(drawParts(c)) }})
	}
	return jobs
}
