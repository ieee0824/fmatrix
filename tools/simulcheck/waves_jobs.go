package main

import (
	"fmt"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

var wavesMethods func(*rowData) []single.Method

func wavesCases() []rectCase {
	var out []rectCase
	for i, tag := range []string{"", "-a", "-b"} {
		for _, k := range []int{1024, 2047, 2560, 3072} {
			out = append(out, rectCase{fmt.Sprintf("waves-%d%s", k, tag), 1440, k, 1440, []uint64{127553, 128553, 129553}[i]})
		}
	}
	return out
}

func wavesJobs() []benchpair.Job {
	if wavesMethods == nil || single.BLASSequence == nil {
		panic("-waves needs GOEXPERIMENT=simd and Accelerate")
	}
	var jobs []benchpair.Job
	for _, c := range wavesCases() {
		jobs = append(jobs, benchpair.Job{Name: c.name, Group: "waves", M: c.m, K: c.k, N: c.n, Methods: func() []single.Method { return wavesMethods(drawParts(c)) }})
	}
	return jobs
}
