package main

import (
	"fmt"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

var powersMethods func(*rowData) []single.Method

func powersCases() []rectCase {
	var out []rectCase
	for i, tag := range []string{"", "-a", "-b"} {
		for _, k := range []int{384, 496, 511, 640} {
			out = append(out, rectCase{fmt.Sprintf("powers-%d%s", k, tag), 1440, k, 1440, []uint64{103553, 104553, 105553}[i]})
		}
	}
	return out
}

func powersJobs() []benchpair.Job {
	if powersMethods == nil || single.BLASSequence == nil {
		panic("-powers needs GOEXPERIMENT=simd and Accelerate")
	}
	var jobs []benchpair.Job
	for _, c := range powersCases() {
		jobs = append(jobs, benchpair.Job{Name: c.name, Group: "powers", M: c.m, K: c.k, N: c.n, Methods: func() []single.Method { return powersMethods(drawRows(c)) }})
	}
	return jobs
}
