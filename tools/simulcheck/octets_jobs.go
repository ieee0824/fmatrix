package main

import (
	"fmt"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

var octetsMethods func(*rowData) []single.Method

func octetsCases() []rectCase {
	var out []rectCase
	for i, tag := range []string{"", "-a", "-b"} {
		for _, n := range []int{480, 960, 1440, 1920} {
			out = append(out, rectCase{fmt.Sprintf("octets-%d%s", n, tag), n, 331, n, []uint64{106553, 107553, 108553}[i] + uint64(n)})
		}
	}
	return out
}

func octetsJobs() []benchpair.Job {
	if octetsMethods == nil || single.BLASSequence == nil {
		panic("-octets needs GOEXPERIMENT=simd and Accelerate")
	}
	var jobs []benchpair.Job
	for _, c := range octetsCases() {
		jobs = append(jobs, benchpair.Job{Name: c.name, Group: "octets", M: c.m, K: c.k, N: c.n, Methods: func() []single.Method { return octetsMethods(drawRows(c)) }})
	}
	return jobs
}
