package main

import (
	"fmt"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

var wordMethods func(*rowData) []single.Method

func wordJobs() []benchpair.Job {
	if wordMethods == nil || single.BLASSequence == nil {
		panic("-word needs GOEXPERIMENT=simd and Accelerate")
	}
	var jobs []benchpair.Job
	for i, tag := range []string{"", "-a", "-b"} {
		for _, shape := range [][2]int{{384, 224}, {1024, 1024}} {
			m, k := shape[0], shape[1]
			c := rectCase{fmt.Sprintf("word-%d%s", m, tag), m, k, m, []uint64{37553, 38553, 39553}[i]}
			jobs = append(jobs, benchpair.Job{Name: c.name, Group: "word", M: c.m, K: c.k, N: c.n,
				Methods: func() []single.Method { return wordMethods(drawRows(c)) }})
		}
	}
	return jobs
}
