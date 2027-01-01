package main

import (
	"fmt"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

var envelopeMethods func(*rowData) []single.Method

func envelopeCases() []rectCase {
	var out []rectCase
	for i, tag := range []string{"", "-a", "-b"} {
		for _, k := range []int{288, 320, 352, 384, 400, 416} {
			out = append(out, rectCase{fmt.Sprintf("envelope-%d%s", k, tag), 1536, k, 1536, []uint64{76553, 77553, 78553}[i]})
		}
	}
	return out
}

func envelopeJobs() []benchpair.Job {
	if envelopeMethods == nil || single.BLASSequence == nil {
		panic("-envelope needs GOEXPERIMENT=simd and Accelerate")
	}
	var jobs []benchpair.Job
	for _, c := range envelopeCases() {
		jobs = append(jobs, benchpair.Job{Name: c.name, Group: "envelope", M: c.m, K: c.k, N: c.n, Methods: func() []single.Method { return envelopeMethods(drawRows(c)) }})
	}
	return jobs
}
