package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
	"fmt"
)

var geometryMethods func(*rowData) []single.Method

func geometryCases() []rectCase {
	var out []rectCase
	for i, tag := range []string{"", "-a", "-b"} {
		for _, n := range []int{384, 768, 1536} {
			out = append(out, rectCase{fmt.Sprintf("geometry-%d%s", n, tag), n, 1024, n, []uint64{64553, 65553, 66553}[i]})
		}
	}
	return out
}

func geometryJobs() []benchpair.Job {
	if geometryMethods == nil || single.BLASSequence == nil {
		panic("-geometry needs GOEXPERIMENT=simd and Accelerate")
	}
	var jobs []benchpair.Job
	for _, c := range geometryCases() {
		jobs = append(jobs, benchpair.Job{Name: c.name, Group: "geometry", M: c.m, K: c.k, N: c.n, Methods: func() []single.Method { return geometryMethods(drawRows(c)) }})
	}
	return jobs
}
