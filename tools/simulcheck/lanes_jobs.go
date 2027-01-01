package main

import (
	"fmt"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

var lanesMethods func(*rowData) []single.Method

func lanesCases() []rectCase {
	var out []rectCase
	for i, tag := range []string{"", "-a", "-b"} {
		for _, k := range []int{512, 768, 1024, 1152} {
			out = append(out, rectCase{fmt.Sprintf("lanes-%d%s", k, tag), 1536, k, 1536, []uint64{70553, 71553, 72553}[i]})
		}
	}
	return out
}

func lanesJobs() []benchpair.Job {
	if lanesMethods == nil || single.BLASSequence == nil {
		panic("-lanes needs GOEXPERIMENT=simd and Accelerate")
	}
	var jobs []benchpair.Job
	for _, c := range lanesCases() {
		jobs = append(jobs, benchpair.Job{Name: c.name, Group: "lanes", M: c.m, K: c.k, N: c.n, Methods: func() []single.Method { return lanesMethods(drawRows(c)) }})
	}
	return jobs
}
