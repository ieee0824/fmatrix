package main

import (
	"fmt"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

var normsMethods func(*rowData) []single.Method

func normsCases() []rectCase {
	var out []rectCase
	for i, tag := range []string{"", "-a", "-b"} {
		for _, k := range []int{4096, 5376, 8192} {
			out = append(out, rectCase{fmt.Sprintf("norms-%d%s", k, tag), 960, k, 960, []uint64{124553, 125553, 126553}[i]})
		}
	}
	return out
}

func normsJobs() []benchpair.Job {
	if normsMethods == nil || single.BLASSequence == nil {
		panic("-norms needs GOEXPERIMENT=simd and Accelerate")
	}
	var jobs []benchpair.Job
	for _, c := range normsCases() {
		jobs = append(jobs, benchpair.Job{Name: c.name, Group: "norms", M: c.m, K: c.k, N: c.n, Methods: func() []single.Method { return normsMethods(drawParts(c)) }})
	}
	return jobs
}
