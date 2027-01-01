package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
	"fmt"
)

var stripeMethods func(*rowData) []single.Method

func stripeCases() []rectCase {
	var out []rectCase
	for i, tag := range []string{"", "-a", "-b"} {
		for _, k := range []int{288, 320, 512, 640, 768, 1024} {
			out = append(out, rectCase{fmt.Sprintf("stripe-%d%s", k, tag), 1536, k, 1536, []uint64{58553, 59553, 60553}[i]})
		}
	}
	return out
}

func stripeJobs() []benchpair.Job {
	if stripeMethods == nil || single.BLASSequence == nil {
		panic("-stripe needs GOEXPERIMENT=simd and Accelerate")
	}
	var jobs []benchpair.Job
	for _, c := range stripeCases() {
		jobs = append(jobs, benchpair.Job{Name: c.name, Group: "stripe", M: c.m, K: c.k, N: c.n, Methods: func() []single.Method { return stripeMethods(drawRows(c)) }})
	}
	return jobs
}
